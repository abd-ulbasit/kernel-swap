package main

import (
	"context"
	"errors"
	"fmt"
	"slices"
)

// begin writes the line of a step before its work. The power cut test cuts the power when it
// sees one, so every step has its own word. docs/CODE.md lists them.
func begin(m machine, name string) { m.Log("step %s", name) }

// step is one thing to do, and how to take it back. undo and disarm may be nil. A disarm runs
// before all undos: it takes away what could bring old memory back.
type step struct {
	name             string
	do, undo, disarm func(context.Context) error
}

// errStuck: an old image could still be started after the pods had gone on writing.
var errStuck = errors.New("neither the loaded kernel nor the plan could be taken away: the pods stay paused, power the machine off and on")

// runSteps does the steps in order. At the first failure it takes back that step, which may have
// done part of its work, and all before it.
func runSteps(ctx context.Context, m machine, steps []step) error {
	for i, s := range steps {
		begin(m, s.name)
		err := ctx.Err()
		if err == nil {
			err = safely(func() error { return s.do(ctx) })
		}
		if err != nil {
			m.Log("failed at %s: %v", s.name, err)
			return errors.Join(fmt.Errorf("%s: %w", s.name, err), unwind(ctx, m, steps[:i+1]))
		}
	}
	return nil
}

// unwind takes the steps back, last first. It goes on after errors, and also when the reason for
// going back is that ctx was cancelled.
func unwind(ctx context.Context, m machine, steps []step) error {
	ctx = context.WithoutCancel(ctx)
	var errs []error
	for _, s := range slices.Backward(steps) {
		if s.disarm == nil {
			continue
		}
		err := safely(func() error { return s.disarm(ctx) })
		errs = append(errs, err)
		if errors.Is(err, errStuck) {
			return errors.Join(errs...)
		}
	}
	for _, s := range slices.Backward(steps) {
		if s.undo == nil {
			continue
		}
		begin(m, "undo-"+s.name)
		if err := safely(func() error { return s.undo(ctx) }); err != nil {
			m.Log("undo of %s failed: %v", s.name, err)
			errs = append(errs, fmt.Errorf("undo %s: %w", s.name, err))
		}
	}
	return errors.Join(errs...)
}

// safely turns a panic into an error, so that the way back still runs.
func safely(do func() error) (err error) {
	defer func() {
		if v := recover(); v != nil {
			err = fmt.Errorf("panic: %v", v)
		}
	}()
	return do()
}
