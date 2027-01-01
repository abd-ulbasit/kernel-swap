// Package patient does work that waits for a disk, and goes on without it when the disk is dead.
//
// Why: nobody can stop a process that waits for a disk which does not answer, kill -9 included. If the
// tool waited itself while the pods stand still, they would stand still for ever. So the work runs
// beside the one who needs it, and is left behind if it has to be.
//
// Seconds do not tell a dead disk from a slow one. With eight programs writing to the same disk a swap
// waited 59 s, and it was a good swap. So time counts only while nothing moves: the disk answered
// no request, and the work itself got no further.
//
// If this were wrong in one direction, a slow disk would end a swap that was going well. In the other,
// a dead disk would hold the pods for ever.
package patient

import (
	"context"
	"errors"
	"fmt"
	"sync/atomic"
	"time"

	"github.com/abd-ulbasit/kernel-swap/internal/node"
)

// ErrNoAnswer: the work was left behind and may still come to an end later.
var ErrNoAnswer = errors.New("no answer from the disk")

const (
	look = time.Second
	// withoutCount is how many times longer the silence may be when nobody counts what the disk answers.
	withoutCount = 5
	// Grace is how long somebody who cannot wait still waits, for a disk that is only slow.
	Grace = 10 * time.Second
)

// findDisk is a variable so that a test can have one that hangs.
var findDisk = Disk

// Ask does work on the disk below a folder, see Work.
func Ask(ctx context.Context, l node.Layout, folder, what string, silence time.Duration, do func(ctx context.Context, beat func()) error) error {
	var moved func() uint64
	var unknown error
	// The search looks the folder up, and that may need the same disk. Nobody can tell yet whether it answers.
	err := Work{What: what + ": find the disk of " + folder, Silence: silence / withoutCount}.Do(ctx, func(context.Context, func()) error {
		moved, unknown = findDisk(l, folder)
		return nil
	})
	if err != nil {
		return err // the search may still run and write to both, so nobody may read them
	}
	err = Work{What: what, Silence: silence, Moved: moved}.Do(ctx, do)
	if errors.Is(err, ErrNoAnswer) {
		return errors.Join(err, unknown) // why it was not seen whether the disk still answers
	}
	return err
}

// Work is something that may have to wait for a disk.
type Work struct {
	What    string
	Silence time.Duration // for so long nothing may move
	// Moved is a number that is another one as soon as the disk has answered something, see Disk.
	// Without it there is no telling, and Silence is taken five times.
	Moved func() uint64
}

// Do runs do and returns what it says. beat is for do to call whenever it got further. After ErrNoAnswer
// do still runs: its ctx has ended, and it must not begin anything new then.
func (w Work) Do(ctx context.Context, do func(ctx context.Context, beat func()) error) error {
	inner, cancel := context.WithCancel(ctx)
	defer cancel()
	var beats atomic.Uint64
	done := beside(func() error { return do(inner, func() { beats.Add(1) }) })
	silence, moved := w.Silence, w.Moved
	if moved == nil {
		silence, moved = withoutCount*silence, func() uint64 { return 0 }
	}
	ticks := time.NewTicker(look)
	defer ticks.Stop()
	disk, steps, since := moved(), beats.Load(), time.Now()
	for {
		select {
		case err := <-done:
			return err
		case <-ctx.Done():
			return w.last(ctx, done)
		case <-ticks.C:
		}
		if d, s := moved(), beats.Load(); d != disk || s != steps {
			disk, steps, since = d, s, time.Now()
		}
		if time.Since(since) >= silence {
			return fmt.Errorf("%s: %w for %s", w.What, ErrNoAnswer, silence)
		}
	}
}

// last waits a little for work that was told to end.
func (w Work) last(ctx context.Context, done <-chan error) error {
	select {
	case err := <-done:
		return err
	case <-time.After(Grace):
		return errors.Join(ctx.Err(), fmt.Errorf("%s: %w for %s", w.What, ErrNoAnswer, Grace))
	}
}

func beside(do func() error) <-chan error {
	done := make(chan error, 1) // nobody may be there any more to take it
	go func() {
		defer func() {
			if p := recover(); p != nil {
				done <- fmt.Errorf("panic: %v", p)
			}
		}()
		done <- do()
	}()
	return done
}
