package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"slices"
	"time"

	"github.com/abd-ulbasit/kernel-swap/internal/facts"
	"github.com/abd-ulbasit/kernel-swap/internal/plan"
)

// try does one step on the way, says if it failed, and lets the next one run.
func try(m machine, out io.Writer, name string, do func() error) error {
	begin(m, name)
	err := safely(do)
	if err != nil {
		m.Log("%s failed: %v", name, err)
		fmt.Fprintf(out, "%s failed: %v\n", name, err)
	}
	return err
}

// bootSteps restores the pods or destroys their images. It always returns 0: k3s must start.
func bootSteps(ctx context.Context, m machine, out io.Writer) (code int) {
	unhold := func() error { return m.Unhold(context.WithoutCancel(ctx)) }
	defer func() {
		if v := recover(); v != nil {
			fmt.Fprintf(out, "panic: %v\n", v)
			try(m, out, "open", unhold)
		}
	}()
	// k3s has been at work on these files since the boot: the images are older than they are.
	if m.K3sRan() {
		begin(m, "k3s-ran")
		nothingToRestore(m, out, unhold, errors.New("k3s already ran since this kernel started"))
		return 0
	}
	begin(m, "read-plan")
	p, err := m.OpenPlan()
	if err == nil {
		// Marked before any process runs: a power cut from here on can never run it twice.
		begin(m, "mark-used")
		err = m.MarkUsed()
	}
	if err != nil {
		nothingToRestore(m, out, unhold, err)
		return 0
	}
	r := result{From: p.From, To: p.To, Facts: p.Facts}
	changes, lost, err := restoreAndCompare(ctx, m, p, out)
	r.Changes = changes
	switch {
	case err != nil:
		r.Outcome = "failed, the pods start again: " + err.Error()
	case lost > 0:
		r.Outcome = fmt.Sprintf("failed, %d losses, the pods start again", lost)
	default:
		r.Outcome = "ok"
	}
	m.Log("%s", r.Outcome)
	fmt.Fprintln(out, r.Outcome)
	finish(ctx, m, p, r, out)
	return 0
}

func nothingToRestore(m machine, out io.Writer, unhold func() error, why error) {
	m.Log("nothing to restore: %v", why)
	fmt.Fprintf(out, "nothing to restore: %v\n", why)
	if m.HasImages() {
		try(m, out, "delete", m.DestroyImages)
	}
	try(m, out, "open", unhold)
}

// restoreAndCompare is the one place that turns a panic during the restore into an abort.
// lost is how many of the changes the pods did not make themselves.
func restoreAndCompare(ctx context.Context, m machine, p *plan.Plan, out io.Writer) (changes []facts.Change, lost int, err error) {
	err = safely(func() error {
		// The early unit did this already. If it failed, traffic must not reach a half built node.
		begin(m, "boot-hold")
		if err := m.Hold(ctx); err != nil {
			return err
		}
		if err := m.Restore(ctx, p); err != nil {
			return err
		}
		begin(m, "compare")
		changes, lost, err = compare(ctx, m, p, out)
		return err
	})
	return changes, lost, err
}

// The restored programs run again while they are looked at. A look can catch one half way, so it
// is repeated. The restore never is.
const looks = 3

var lookAgain = time.Second

func compare(ctx context.Context, m machine, p *plan.Plan, out io.Writer) (changes []facts.Change, lost int, err error) {
	for i := range looks {
		if i > 0 {
			select {
			case <-ctx.Done():
				return changes, lost, ctx.Err()
			case <-time.After(lookAgain):
			}
		}
		var losses []facts.Change
		changes, losses, err = lookAt(ctx, m, p)
		lost = len(losses)
		if err != nil {
			m.Log("look %d failed: %v", i+1, err)
			continue
		}
		for _, c := range changes {
			word := "changed by itself"
			if slices.Contains(losses, c) {
				word = "LOST"
			}
			m.Log("look %d, %s %s: %s -> %s", i+1, word, c.Key, c.Before, c.After)
		}
		if lost == 0 {
			return changes, 0, nil
		}
		printChanges(out, losses)
	}
	return changes, lost, err
}

func lookAt(ctx context.Context, m machine, p *plan.Plan) (changes, lost []facts.Change, err error) {
	// The restored processes have new numbers.
	n, err := m.ReadNode()
	if err != nil {
		return nil, nil, err
	}
	now, err := m.Facts(ctx, n)
	if err != nil {
		return nil, nil, err
	}
	changes = facts.Compare(p.Facts, now)
	return changes, facts.Losses(changes, now), nil
}

// finish opens the traffic, after the pods passed or after they were taken down.
func finish(ctx context.Context, m machine, p *plan.Plan, r result, out io.Writer) {
	whole := context.WithoutCancel(ctx)
	ok := r.Outcome == "ok"
	if ok {
		try(m, out, "wait-address", func() error { return m.WaitAddress(ctx) })
	} else {
		try(m, out, "abort", func() error { return m.Abort(whole, p) })
	}
	try(m, out, "open", func() error { return m.Unhold(whole) })
	if ok {
		// Right after the traffic is open, and while the saved connections are still on disk.
		try(m, out, "nudge", func() error {
			clients, err := m.Nudge(ctx)
			m.Log("nudged %d clients", clients)
			return err
		})
		r.Done = try(m, out, "mark-done", m.MarkDone) == nil
		try(m, out, "delete", m.DropImages)
	} else {
		try(m, out, "delete", m.DestroyImages)
	}
	r.When = time.Now().UTC()
	try(m, out, "record", func() error { return m.Record(r) })
	try(m, out, "close-pipes", m.CloseShims)
}

// discard runs before every start of k3s: a plan or a loaded kernel must never meet newer files.
// The images go only if no other kernel-swap is at work on them.
func discard(ctx context.Context, m machine, free bool) {
	try(m, io.Discard, "discard", func() error {
		return errors.Join(safely(func() error { return m.UnloadKernel(ctx) }), safely(m.DiscardPlan))
	})
	if free && m.HasImages() {
		try(m, io.Discard, "delete", m.DestroyImages)
	}
}
