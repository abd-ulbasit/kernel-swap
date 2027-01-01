package quiet

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"
)

// deadDisk stops answering at one command. A process that waits for such a disk cannot be killed, so
// Run does not return after a cancel either.
type deadDisk struct {
	*world
	at      string // how the command begins, with "(all" at the end of those when everything is frozen
	answers chan struct{}
	stuck   chan struct{}
	says    error
}

func (d *deadDisk) Run(ctx context.Context, in []byte, name string, args ...string) ([]byte, error) {
	line := strings.Join(append([]string{name}, args...), " ")
	if d.allFrozen() {
		line += " (all frozen)"
	}
	if !strings.HasPrefix(line, d.at) {
		return d.world.Run(ctx, in, name, args...)
	}
	close(d.stuck)
	<-d.answers
	return nil, d.says
}

func (w *world) dead(at string) *deadDisk {
	return &deadDisk{world: w, at: at, answers: make(chan struct{}), stuck: make(chan struct{})}
}

// quickly makes the limits short enough for a test.
func quickly(t *testing.T, one, two time.Duration) {
	oldStart, oldAnswer, oldGrace := headStart, answer, grace
	headStart, answer, grace = 10*time.Millisecond, one, two
	t.Cleanup(func() { headStart, answer, grace = oldStart, oldAnswer, oldGrace })
}

var hangs = map[string]string{
	"the first write":  "sync -f /data",
	"the second write": "sync -f /data (all",
	"the last sync":    "sync (all",
	"the remount":      "mount -o remount,rw,nosuid,relatime,nodiscard",
	"the way back":     "mount -o remount,rw,nosuid,relatime,discard=async",
}

// beside runs Make beside the test. cancel, if given, comes when the disk is stuck.
func beside(t *testing.T, d *deadDisk, cancel bool) error {
	t.Helper()
	ctx, stop := context.WithCancel(t.Context())
	defer stop()
	ended := make(chan error, 1)
	go func() { _, err := Make(ctx, d, d.root); ended <- err }()
	if cancel {
		<-d.stuck
		time.Sleep(50 * time.Millisecond) // the others are frozen by now
		stop()
	}
	select {
	case err := <-ended:
		<-d.stuck // or the test did not show anything
		return err
	case <-time.After(20 * time.Second):
		t.Fatalf("still waiting for the disk, all others frozen: %v", d.allFrozen())
		return nil
	}
}

// With everything frozen, sshd too, nobody could stop the wait. Only a reset would be left, and the
// pods would lose all that they have in memory.
func TestADiskThatNeverAnswers(t *testing.T) {
	quickly(t, 200*time.Millisecond, 50*time.Millisecond)
	for name, at := range hangs {
		t.Run(name, func(t *testing.T) {
			d := newWorld(t).dead(at)
			if name == "the way back" {
				d.busy = []string{"0 1"} // so that there is one
			}
			err := beside(t, d, false)
			if err == nil || !strings.Contains(err.Error(), "no answer") {
				t.Errorf("got %v", err)
			}
			d.asBefore(name)
			// The kernel tells an error once, and this command may have it.
			if got := Unwritten(d.root); !strings.Contains(got, "no answer") {
				t.Errorf("remembered %q", got)
			}
			if strings.Contains(err.Error(), "cgroup") {
				t.Errorf("it tried to remove a group that still holds a process: %v", err)
			}
			if d.get("sys/fs/cgroup/kernel-swap/cgroup.procs") != d.get("sys/fs/cgroup/user.slice/a.scope/cgroup.procs") {
				t.Error("not back in the old group")
			}
		})
	}
}

func TestACancelWhileADiskDoesNotAnswer(t *testing.T) {
	quickly(t, time.Hour, 50*time.Millisecond)
	for name, at := range hangs {
		if name == "the way back" {
			continue // the cancel was before it
		}
		t.Run(name, func(t *testing.T) {
			d := newWorld(t).dead(at)
			if err := beside(t, d, true); !errors.Is(err, context.Canceled) || !strings.Contains(err.Error(), "no answer") {
				t.Errorf("got %v", err)
			}
			d.asBefore(name)
			if Unwritten(d.root) == "" {
				t.Error("nothing remembered")
			}
		})
	}
}

// Another program waits for the same disk and cannot be frozen.
func TestADiskThatHoldsAnotherProgramToo(t *testing.T) {
	quickly(t, time.Hour, 50*time.Millisecond)
	d := newWorld(t).dead("sync -f /data")
	d.slow = "user.slice"
	if err := beside(t, d, false); err == nil || !strings.Contains(err.Error(), "user.slice still runs") || !strings.Contains(Unwritten(d.root), "no answer") {
		t.Errorf("got %v, remembered %q", err, Unwritten(d.root))
	}
	d.asBefore("user.slice")
}

// A cancel, and the write ends well a moment later. That is no reason to refuse the next swap.
func TestACancelAndAGoodWrite(t *testing.T) {
	quickly(t, time.Hour, 10*time.Second)
	for _, says := range []error{nil, boom} {
		d := newWorld(t).dead("sync -f /data")
		d.says = says
		go func() {
			<-d.stuck
			time.Sleep(200 * time.Millisecond)
			close(d.answers)
		}()
		err := beside(t, d, true)
		if !errors.Is(err, context.Canceled) || errors.Is(err, boom) != (says != nil) || (Unwritten(d.root) != "") != (says != nil) {
			t.Errorf("disk says %v: got %v, remembered %q", says, err, Unwritten(d.root))
		}
	}
}

func TestAnErrorIsToldOnce(t *testing.T) {
	w := newWorld(t)
	w.fail = "sync -f /data"
	if _, err := Make(t.Context(), w, w.root); err == nil || strings.Count(err.Error(), "boom") != 1 {
		t.Errorf("got %v", err)
	}
}

// panics: a fault of our own in the middle of a write, while all others are frozen.
type panics struct{ *world }

func (p panics) Run(ctx context.Context, in []byte, name string, args ...string) ([]byte, error) {
	if name == "sync" && p.allFrozen() {
		panic("our own fault")
	}
	return p.world.Run(ctx, in, name, args...)
}

func TestAPanicInAWriteIsTakenBack(t *testing.T) {
	w := newWorld(t)
	if _, err := Make(t.Context(), panics{w}, w.root); err == nil || !strings.Contains(err.Error(), "our own fault") {
		t.Errorf("got %v", err)
	}
	w.asBefore("panic")
}
