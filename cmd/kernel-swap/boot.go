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

// bootSteps restores the pods or destroys their images. It returns 1 only if clients may still be
// cut off: then systemd runs the unit's last word, "hold off". k3s starts either way.
func bootSteps(ctx context.Context, m machine, out io.Writer) (code int) {
	defer func() {
		if v := recover(); v != nil {
			fmt.Fprintf(out, "panic: %v\n", v)
			code = 1
		}
	}()
	if m.Work() != "" { // not a boot: somebody started the unit again after a program was killed
		return report(out, holdOff(ctx, m, out))
	}
	// k3s has been at work on these files since the boot: the images are older than they are.
	if m.K3sRan() {
		begin(m, "k3s-ran")
		return nothingToRestore(ctx, m, out, errors.New("k3s already ran since this kernel started"))
	}
	late, err := holdAgain(ctx, m, out)
	if err != nil {
		return nothingToRestore(ctx, m, out, err)
	}
	begin(m, "read-plan")
	p, err := m.OpenPlan()
	if err == nil {
		// Marked before any process runs: a power cut from here on can never run it twice.
		begin(m, "mark-used")
		err = m.MarkUsed()
	}
	if err != nil {
		return nothingToRestore(ctx, m, out, err)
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
		if n := tellEnded(m, changes, out); n > 0 {
			r.Outcome = fmt.Sprintf("ok, but %d of the programs ended right after the restore", n)
		}
	}
	m.Log("%s", r.Outcome)
	fmt.Fprintln(out, r.Outcome)
	if err == nil && lost == 0 {
		err = accept(ctx, m, r, late, out)
	} else {
		err = takeDown(ctx, m, p, r, out)
	}
	try(m, out, "close-pipes", m.CloseShims)
	return report(out, err)
}

// holdAgain blocks the traffic after a jump. The early unit did this already, before the network came
// up. late says that it did not: then clients met a kernel without their sockets. This comes before
// the plan is read, because reading all images takes long.
func holdAgain(ctx context.Context, m machine, out io.Writer) (late, err error) {
	if !m.AfterJump() {
		return nil, nil
	}
	if !m.Held(ctx) {
		late = errors.New("the traffic was not blocked from the start of this kernel, so open connections may be cut off")
		m.Log("%v", late)
		fmt.Fprintln(out, late)
	}
	return late, try(m, out, "boot-hold", func() error { return m.Hold(ctx) })
}

// tellEnded names the programs that came to their own end between the restore and now. k3s does with
// each what its pod asks for: a new start, or nothing. The other pods do not depend on it.
// It returns how many there are.
func tellEnded(m machine, changes []facts.Change, out io.Writer) (n int) {
	for _, c := range changes {
		if pod, container, ok := facts.Ended(c.Key); ok {
			n++
			name := pod + "container/" + container
			m.Log("%s ended by itself after it was restored", name)
			fmt.Fprintf(out, "%s ended by itself after it was restored, and k3s decides whether it starts again\n", name)
		}
	}
	return n
}

func nothingToRestore(ctx context.Context, m machine, out io.Writer, why error) int {
	m.Log("nothing to restore: %v", why)
	fmt.Fprintf(out, "nothing to restore: %v\n", why)
	if m.HasImages() {
		try(m, out, "delete", m.DestroyImages)
	}
	return report(out, open(ctx, m, out))
}

// restoreAndCompare is the one place that turns a panic during the restore into an abort.
// lost is how many of the changes the pods did not make themselves.
func restoreAndCompare(ctx context.Context, m machine, p *plan.Plan, out io.Writer) (changes []facts.Change, lost int, err error) {
	err = safely(func() error {
		// If this program is killed from here on, the next one knows that pods may run.
		if err := m.BeginWork(restoring); err != nil {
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

func wait(ctx context.Context, d time.Duration) error {
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-time.After(d):
		return nil
	}
}

func compare(ctx context.Context, m machine, p *plan.Plan, out io.Writer) (changes []facts.Change, lost int, err error) {
	for i := range looks {
		if i > 0 {
			if err := wait(ctx, lookAgain); err != nil {
				return changes, lost, err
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
	n, err := m.ReadRestored()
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

// accept lets the clients in, after the pods passed. From here on nothing takes the pods down
// again. The error says that clients cannot reach them. late is what may have cut them off before.
func accept(ctx context.Context, m machine, r result, late error, out io.Writer) error {
	try(m, out, "end-work", m.EndWork)
	address := try(m, out, "wait-address", func() error { return m.WaitAddress(ctx) })
	opened := open(ctx, m, out)
	// Right after the traffic is open, and while the saved connections are still on disk.
	try(m, out, "nudge", func() error {
		n, err := m.Nudge(ctx)
		m.Log("nudged %d ends of connections", n)
		return err
	})
	marked := try(m, out, "mark-done", m.MarkDone)
	try(m, out, "delete", m.DropImages)
	if err := errors.Join(late, address, opened); err != nil {
		r.Outcome = "the pods are back, but clients may not reach them: " + err.Error()
	}
	r.Done = errors.Join(late, address, opened, marked) == nil
	record(m, r, out)
	return opened
}

// takeDown removes all that was restored, so that k3s can start as after a normal boot. If it
// cannot, the traffic stays blocked and the machine restarts: a second database beside the first
// on the same files is the worst that can happen.
func takeDown(ctx context.Context, m machine, p *plan.Plan, r result, out io.Writer) error {
	ctx = context.WithoutCancel(ctx)
	err := try(m, out, "abort", func() error { return m.Abort(ctx, p) })
	if err != nil {
		r.Outcome += "; " + errHalf.Error()
		record(m, r, out)
		return restart(ctx, m, out)
	}
	try(m, out, "end-work", m.EndWork)
	opened := open(ctx, m, out)
	try(m, out, "delete", m.DestroyImages)
	record(m, r, out)
	return opened
}

func record(m machine, r result, out io.Writer) {
	r.When = time.Now().UTC()
	try(m, out, "record", func() error { return m.Record(r) })
}
