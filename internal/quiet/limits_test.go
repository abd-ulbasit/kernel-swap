package quiet

import (
	"context"
	"errors"
	"os"
	"slices"
	"strings"
	"testing"
	"testing/synctest"
	"time"
)

// The other tests make the limits short. Here they are the real ones, and the clock is a pretended one. So
// each number below is how long the pods and all other programs would stand still.

func ticking(w *world) { wait = func(d time.Duration) { time.Sleep(d); w.step(d) } }

func TestADeadDiskHoldsTheMachineForTwoMinutesAndALittle(t *testing.T) {
	for name, at := range hangs {
		t.Run(name, func(t *testing.T) {
			w := newWorld(t)
			if name == "the way back" {
				w.busy = []string{"0 1"}
			}
			d := w.dead(at)
			synctest.Test(t, func(t *testing.T) {
				ticking(w)
				d.answers, d.stuck = make(chan struct{}), make(chan struct{})
				defer close(d.answers)
				start := time.Now()
				_, err := Make(t.Context(), d, d.root)
				if took := time.Since(start); took < 2*time.Minute || took > 2*time.Minute+11*time.Second {
					t.Errorf("it took %s", took)
				}
				if err == nil || !strings.Contains(err.Error(), "no answer") {
					t.Errorf("got %v", err)
				}
				<-d.stuck
			})
			d.asBefore(name)
		})
	}
}

// slow is a disk on which every command that waits for it takes a while.
type slow struct {
	*world
	each time.Duration
}

func (s slow) Run(ctx context.Context, in []byte, name string, args ...string) ([]byte, error) {
	if name == "sync" || name == "mount" {
		time.Sleep(s.each)
	}
	return s.world.Run(ctx, in, name, args...)
}

// There are eleven such commands, and some run beside others. Each one alone stays far below the limit.
func TestTheLimitIsOneForAll(t *testing.T) {
	for each, good := range map[time.Duration]bool{10 * time.Second: true, 20 * time.Second: false} {
		w := newWorld(t)
		synctest.Test(t, func(t *testing.T) {
			ticking(w)
			start := time.Now()
			_, err := Make(t.Context(), slow{w, each}, w.root)
			took := time.Since(start)
			if (err == nil) != good || took > 2*time.Minute+11*time.Second {
				t.Errorf("%s for each: after %s %v", each, took, err)
			}
			if good && took < time.Minute {
				t.Errorf("%s for each: only %s, so this shows nothing", each, took)
			}
			time.Sleep(time.Hour) // what was left behind comes to an end
		})
	}
}

// A program that waits for the dead disk cannot be frozen. That ends the swap after a minute, and the way
// back may not wait two more for the same disk.
func TestADeadDiskThatStopsTheFreeze(t *testing.T) {
	old := freezeLimit
	freezeLimit = time.Minute // what it is outside the tests
	t.Cleanup(func() { freezeLimit = old })
	w := newWorld(t)
	w.slow = "user.slice"
	d := w.dead("sync -f /data")
	synctest.Test(t, func(t *testing.T) {
		ticking(w)
		d.answers, d.stuck = make(chan struct{}), make(chan struct{})
		defer close(d.answers)
		start := time.Now()
		_, err := Make(t.Context(), remountsToo{d}, d.root)
		if took := time.Since(start); took > time.Minute+17*time.Second {
			t.Errorf("it took %s: %v", took, err)
		}
	})
}

// remountsToo: the way back of btrfs waits for the same disk.
type remountsToo struct{ *deadDisk }

func (r remountsToo) Run(ctx context.Context, in []byte, name string, args ...string) ([]byte, error) {
	if strings.HasPrefix(strings.Join(args, " "), "-o remount,rw,nosuid,relatime,discard=async") {
		<-r.answers
	}
	return r.deadDisk.Run(ctx, in, name, args...)
}

// kill -9 can come at any moment, and then nobody writes down what the disk said. So it has to be
// written down before, and be gone only when all went well.
func TestTheMarkIsThereBeforeTheFirstWrite(t *testing.T) {
	w := newWorld(t)
	m := marked{world: w}
	back, err := Make(t.Context(), &m, w.root)
	if err != nil {
		t.Fatal(err)
	}
	if m.writes < 5 || len(m.without) != 0 {
		t.Errorf("of %d writes these ran without the mark: %q", m.writes, m.without)
	}
	if got := Unwritten(w.root); got != "" {
		t.Errorf("all went well, and the mark says %q", got)
	}
	back()
	if got := Unwritten(w.root); got != "" {
		t.Errorf("after the way back the mark says %q", got)
	}
}

type marked struct {
	*world
	writes  int
	without []string
}

func (m *marked) Run(ctx context.Context, in []byte, name string, args ...string) ([]byte, error) {
	if name == "sync" || name == "mount" {
		m.writes++
		if !strings.Contains(Unwritten(m.root), "ended") {
			m.without = append(m.without, strings.Join(append([]string{name}, args...), " "))
		}
	}
	return m.world.Run(ctx, in, name, args...)
}

func (w *world) synced() bool {
	return slices.ContainsFunc(w.events, func(e string) bool { return strings.HasPrefix(e, "sync") })
}

// The swap failed for another reason, and the disks said that all is well.
func TestNoMarkStaysWhenTheDisksWereGood(t *testing.T) {
	w := newWorld(t)
	w.busy = []string{"0 1"}
	if _, err := Make(t.Context(), w, w.root); err == nil || Unwritten(w.root) != "" {
		t.Errorf("got %v, mark %q", err, Unwritten(w.root))
	}
}

func TestAnOldMarkIsNeverOverwritten(t *testing.T) {
	w := newWorld(t)
	w.put(errorMark, "what the disk said last time")
	_, err := Make(t.Context(), w, w.root)
	if err == nil || !strings.Contains(err.Error(), "what the disk said last time") || w.synced() {
		t.Errorf("got %v after %q", err, w.events)
	}
	if got := Unwritten(w.root); got != "what the disk said last time" {
		t.Errorf("the mark says %q", got)
	}
}

func TestNoWriteWithoutTheMark(t *testing.T) {
	w := newWorld(t)
	w.put("run/other", "")
	if err := os.Symlink("nowhere", w.file("run/kernel-swap")); err != nil { // no mark is there, and none can be made
		t.Fatal(err)
	}
	if _, err := Make(t.Context(), w, w.root); err == nil || w.synced() {
		t.Errorf("got %v after %q", err, w.events)
	}
}

func TestAWriteErrorReplacesTheMark(t *testing.T) {
	w := newWorld(t)
	w.fail = "sync -f /data"
	if _, err := Make(t.Context(), w, w.root); !errors.Is(err, boom) || !strings.Contains(Unwritten(w.root), "boom") {
		t.Errorf("got %v, mark %q", err, Unwritten(w.root))
	}
}
