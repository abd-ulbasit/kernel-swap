package main

import (
	"context"
	"time"

	"github.com/abd-ulbasit/kernel-swap/internal/boot"
	"github.com/abd-ulbasit/kernel-swap/internal/node"
	"github.com/abd-ulbasit/kernel-swap/internal/patient"
	"github.com/abd-ulbasit/kernel-swap/internal/plan"
	"github.com/abd-ulbasit/kernel-swap/internal/save"
)

// This file holds what asks the disk of the images and of the log while pods stand still or are cut off.
// Nothing here may wait for ever: see internal/patient.

// silence is how long the disk may answer nothing at all. After two minutes Linux itself reports a
// waiting task as hung.
const silence = 2 * time.Minute

// Tests replace these to have a disk that does not answer.
var (
	sealPlan    = plan.Seal
	discardPlan = plan.Discard
	replace     = save.Replace
	room        = save.Room
	roomAtAll   = save.RoomAtAll
)

func (m *real) Seal(ctx context.Context, p *plan.Plan) error {
	return patient.Ask(ctx, m.l, m.dir, "seal the plan", silence, func(ctx context.Context, beat func()) error {
		return sealPlan(ctx, m.dir, p, beat)
	})
}

func (m *real) Room(ctx context.Context, n node.Node) error {
	return patient.Ask(ctx, m.l, m.dir, "ask the disks for room", silence, func(context.Context, func()) error {
		return room(m.l, n, m.dir)
	})
}

// DiscardPlan takes the plan away. only says that nothing else keeps the old memory away from this machine:
// then the pods have to wait for it. If the kernel is unloaded they need not, and it may happen later.
func (m *real) DiscardPlan(only bool) error {
	wait := patient.Grace
	if only {
		wait = silence
	}
	return patient.Ask(context.Background(), m.l, m.dir, "take the plan away", wait, func(context.Context, func()) error {
		return discardPlan(m.dir)
	})
}

// keepPort: the boot units get no flags, and the wrong port would lock the owner out.
func (m *real) keepPort(ctx context.Context, file string, data []byte) error {
	return patient.Ask(ctx, m.l, m.logDir, "write down the SSH port", silence, func(context.Context, func()) error {
		return replace(file, data)
	})
}

// Jump waits for the log first: a line that arrives later would be a write in the middle of the jump.
func (m *real) Jump(ctx context.Context) error {
	if last := m.lastLine(); last != nil {
		err := patient.Ask(ctx, m.l, m.logDir, "write the log", silence, func(context.Context, func()) error { <-last.done; return nil })
		if err != nil {
			return err
		}
	}
	return boot.Jump(ctx, m.r, m.l.Path("/"))
}
