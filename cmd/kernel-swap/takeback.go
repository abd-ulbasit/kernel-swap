package main

import (
	"context"
	"errors"
	"fmt"
	"io"
)

// What can be under way when a program is killed. The mark is in /run, so it ends with the kernel.
const (
	saving    = "save"
	restoring = "restore"
)

// errHalf: some pods run, some do not, and only a restart puts that right.
var errHalf = errors.New("the pods are half restored and could not be taken down: the machine has to restart, and then boots normally")

// takeBack puts right what a killed swap or boot left behind. The caller holds the lock, so nobody
// is at work on it any more. Half restored pods end in a restart: neither may their traffic open nor
// k3s start beside them.
func takeBack(ctx context.Context, m machine, out io.Writer) error {
	ctx = context.WithoutCancel(ctx)
	switch work := m.Work(); work {
	case "":
		return nil
	case saving:
		m.Log("a swap was killed before the jump")
		return wakePods(ctx, m, out)
	default:
		m.Log("a restore was killed: %q", work)
		return restart(ctx, m, out)
	}
}

// wakePods is the way back of a swap that cannot go it itself any more. The kernel and the plan
// go first: the pods must not write while their old memory can still be started.
func wakePods(ctx context.Context, m machine, out io.Writer) error {
	unarmed := safely(func() error { return disarm(m)(ctx) })
	if errors.Is(unarmed, errStuck) {
		return unarmed
	}
	err := try(m, out, "undo-save", func() error { return m.Resume(ctx) })
	// Also when one of them stays frozen: k3s starts in any case, and the others have clients.
	err = errors.Join(err, try(m, out, "undo-hold", func() error { return m.Unhold(ctx) }))
	if err == nil { // else the next start of k3s tries again
		err = m.EndWork()
	}
	return errors.Join(unarmed, err)
}

// restart does not come back if it works. The plan is marked as used, so nothing is restored again.
func restart(ctx context.Context, m machine, out io.Writer) error {
	return errors.Join(errHalf, try(m, out, "restart", func() error { return m.Restart(ctx) }))
}

// open lets the traffic through. Clients that stay cut off are as bad as pods that are gone, so it
// is tried again.
func open(ctx context.Context, m machine, out io.Writer) (err error) {
	for range looks {
		err = try(m, out, "open", func() error { return m.Unhold(context.WithoutCancel(ctx)) })
		if err == nil {
			return nil
		}
		wait(ctx, lookAgain)
	}
	return fmt.Errorf("the traffic is still blocked: %w", err)
}

// holdOff is the boot unit's last word, and a person's way to open the traffic.
func holdOff(ctx context.Context, m machine, out io.Writer) error {
	if err := takeBack(ctx, m, out); err != nil {
		return err
	}
	return m.Unhold(ctx)
}

// discard runs before every start of k3s: a plan or a loaded kernel must never meet newer files.
// The rest is done only if no other kernel-swap is at work.
func discard(ctx context.Context, m machine, free bool, out io.Writer) {
	if free {
		if err := takeBack(ctx, m, out); err != nil {
			m.Log("not taken back: %v", err)
			free = false // the images folder holds what a person needs to repair it
		}
	}
	try(m, out, "discard", func() error {
		unload := safely(func() error { return m.UnloadKernel(ctx) })
		return errors.Join(unload, safely(func() error { return m.DiscardPlan(unload != nil) }))
	})
	if free && m.HasImages() {
		try(m, out, "delete", m.DestroyImages)
	}
}
