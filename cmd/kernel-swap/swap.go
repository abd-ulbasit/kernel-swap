package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"strings"
	"time"

	"github.com/abd-ulbasit/kernel-swap/internal/facts"
	"github.com/abd-ulbasit/kernel-swap/internal/node"
	"github.com/abd-ulbasit/kernel-swap/internal/plan"
)

const untouchedWords = "Nothing was touched."

// reasonsFor lists why no swap can start.
func reasonsFor(ctx context.Context, m machine, n node.Node, kernel string) ([]string, error) {
	reasons, err := m.MachineReasons(ctx, n, kernel)
	if err != nil {
		return nil, err
	}
	verdicts, err := m.Verdicts(ctx, n)
	if err != nil {
		return nil, err
	}
	for _, v := range verdicts {
		for _, r := range v.Reasons {
			reasons = append(reasons, "pod "+v.Pod+" will not survive, because "+r)
		}
	}
	return reasons, nil
}

// look reads the node and judges it, before anything is touched.
func look(ctx context.Context, m machine, kernel string) (n node.Node, reasons []string, from string, err error) {
	err = safely(func() error {
		if n, err = m.ReadNode(); err != nil {
			return err
		}
		if reasons, err = reasonsFor(ctx, m, n, kernel); err != nil {
			return err
		}
		from, err = m.Kernel()
		return err
	})
	return n, reasons, from, err
}

func swap(ctx context.Context, m machine, kernel string, dry bool, out io.Writer) int {
	begin(m, "check")
	if m.Work() != "" {
		fmt.Fprintf(out, "An earlier swap was killed. \"systemctl start k3s\" takes it back. %s\n", untouchedWords)
		return 1
	}
	first, reasons, from, err := look(ctx, m, kernel)
	if err != nil {
		fmt.Fprintf(out, "cannot check the node: %v\n%s\n", err, untouchedWords)
		return 1
	}
	if len(reasons) > 0 {
		fmt.Fprintf(out, "%s\n%s\nA normal reboot into %s still works: the pods start again there.\n",
			strings.Join(reasons, "\n"), untouchedWords, kernel)
		return 3
	}
	for _, w := range m.Warnings(ctx) {
		fmt.Fprintln(out, "note: "+w)
	}
	p := &plan.Plan{ID: plan.NewID(), From: from, To: kernel, Created: time.Now().UTC()}
	steps := saveSteps(m, first, p, out)
	if dry {
		return dryRun(ctx, m, p, steps, out)
	}
	// From here on the last swap is this one, and it is not done: verify must say so.
	note := func(outcome string) error {
		return m.Record(result{When: time.Now().UTC(), From: from, To: kernel, Outcome: outcome})
	}
	started := step{name: "note", do: func(context.Context) error { return note("started, not finished") }}
	steps = append(append([]step{started}, steps...), step{name: "jump", do: m.Jump})
	if err := runSteps(ctx, m, steps); err != nil {
		fmt.Fprintf(out, "the swap failed and was taken back: %v\n", err)
		try(m, out, "record", func() error { return note("failed before the jump: " + err.Error()) })
		return 1
	}
	return 0
}

// disarm unloads the second kernel and ends the plan. Either one is enough to be safe.
func disarm(m machine) func(context.Context) error {
	return func(ctx context.Context) error {
		begin(m, "undo-load")
		unload := safely(func() error { return m.UnloadKernel(ctx) })
		begin(m, "undo-plan")
		discard := safely(func() error { return m.DiscardPlan(unload != nil) })
		if unload != nil && discard != nil {
			return fmt.Errorf("%w: %w", errStuck, errors.Join(unload, discard))
		}
		return errors.Join(unload, discard)
	}
}

// saveSteps are the steps up to a sealed plan. On the way back the kernel is unloaded and the plan
// ended first, then: resume, open the traffic, start k3s, delete the images.
func saveSteps(m machine, first node.Node, p *plan.Plan, out io.Writer) []step {
	without := func(f func() error) func(context.Context) error {
		return func(context.Context) error { return f() }
	}
	return []step{
		// Also a swap that is taken back starts k3s again, so the numbers must be right before it stops.
		{name: "weights", do: func(ctx context.Context) error {
			changes, err := m.FixWeights(ctx, first)
			for _, c := range changes {
				m.Log("%s", c)
			}
			if err != nil {
				return err
			}
			return m.WaitWeights(ctx)
		}},
		{name: "images", do: without(m.NewImages), undo: without(m.DestroyImages)},
		{name: "load", do: func(ctx context.Context) error { return m.LoadKernel(ctx, p.To, p.ID) }, disarm: disarm(m)},
		// Whoever starts k3s after this program was killed knows by it that pods may be paused.
		{name: "begin-work", do: without(func() error { return m.BeginWork(saving) }), undo: without(m.EndWork)},
		{name: "stop-k3s", do: m.StopK3s, undo: m.StartK3s},
		{name: "hold", do: m.Hold, undo: m.Unhold},
		// With k3s stopped the pods cannot change any more, so what is read now is what is saved.
		{name: "reread", do: func(ctx context.Context) error {
			n, err := m.ReadNode()
			if err != nil {
				return err
			}
			p.Node = n
			reasons, err := reasonsFor(ctx, m, n, p.To)
			if err == nil && len(reasons) > 0 {
				err = errors.New(strings.Join(reasons, "; "))
			}
			return err
		}},
		{name: "facts", do: func(ctx context.Context) (err error) {
			p.Facts, err = m.Facts(ctx, p.Node)
			return err
		}},
		{name: "save",
			do:   func(ctx context.Context) error { return m.Save(ctx, p.Node) },
			undo: m.Resume},
		{name: "seal", do: func(ctx context.Context) error {
			if err := m.Seal(ctx, p); err != nil {
				return err
			}
			return m.Room(ctx, p.Node) // as late as it can be: other programs still write to the disks
		}},
	}
}

// dryRun resumes after the seal, says what the pause changed, and takes everything back.
func dryRun(ctx context.Context, m machine, p *plan.Plan, steps []step, out io.Writer) int {
	steps = append(steps, step{name: "dry-compare", do: func(ctx context.Context) error {
		unarmed := disarm(m)(context.WithoutCancel(ctx))
		if errors.Is(unarmed, errStuck) {
			return unarmed
		}
		if err := m.Resume(ctx); err != nil {
			return errors.Join(unarmed, err)
		}
		changes, lost, err := compare(ctx, m, p, out)
		if lost > 0 {
			err = errors.Join(err, fmt.Errorf("the pods lost %d things", lost))
		}
		fmt.Fprintf(out, "%d more things changed because the pods went on running, see the log\n", len(changes)-lost)
		return errors.Join(unarmed, err)
	}})
	err := runSteps(ctx, m, steps)
	if err == nil {
		err = unwind(ctx, m, steps)
	}
	if err != nil {
		fmt.Fprintf(out, "the dry run failed: %v\n", err)
		return 1
	}
	fmt.Fprintln(out, "dry run done: the pods were saved and resumed, the images are deleted")
	return 0
}

func printChanges(out io.Writer, changes []facts.Change) {
	for _, c := range changes {
		fmt.Fprintf(out, "%s: %s -> %s\n", c.Key, c.Before, c.After)
	}
}
