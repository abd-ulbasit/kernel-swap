package quiet

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"
)

// A program hears of a failed write at its next fsync. It hears nothing after the jump: the new kernel
// does not know of the error, and a database would believe that its data is safe. "sync" alone never
// fails. So nobody may jump after such an error, also not at the second try, when the kernel does not
// tell it again.
func TestAWriteErrorIsRememberedUntilTheNextBoot(t *testing.T) {
	w := newWorld(t)
	w.fail = "sync -f /data (all"
	if _, err := Make(t.Context(), w, w.root); !errors.Is(err, boom) {
		t.Fatal(err)
	}
	if got := Unwritten(w.root); !strings.Contains(got, "/data") {
		t.Errorf("remembered: %q", got)
	}
	w = newWorld(t)
	if _, err := Make(t.Context(), w, w.root); err != nil || Unwritten(w.root) != "" {
		t.Errorf("%v, %q", err, Unwritten(w.root))
	}
	// A cancel is no broken disk.
	w = newWorld(t)
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if _, err := Make(ctx, w, w.root); !errors.Is(err, context.Canceled) || Unwritten(w.root) != "" || len(w.events) != 0 {
		t.Errorf("%v, %q, after %q", err, Unwritten(w.root), w.events)
	}
}

// A mark that cannot be read is no free way: what the disks said is then not known.
func TestAMarkThatCannotBeReadStopsTheSwap(t *testing.T) {
	w := newWorld(t)
	if err := os.MkdirAll(filepath.Join(w.root, errorMark), 0o755); err != nil { // a folder in its place
		t.Fatal(err)
	}
	if got := Unwritten(w.root); got == "" {
		t.Error("nothing remembered")
	}
	if _, err := Make(t.Context(), w, w.root); err == nil || !strings.Contains(err.Error(), "an earlier swap") {
		t.Errorf("got %v", err)
	}
}

// slowDisk never gets everything written while others go on writing. Then it says late.
type slowDisk struct {
	*world
	late error
}

func (s slowDisk) Run(ctx context.Context, in []byte, name string, args ...string) ([]byte, error) {
	if name == "sync" && !s.allFrozen() {
		for !s.allFrozen() {
			time.Sleep(time.Millisecond)
		}
		time.Sleep(50 * time.Millisecond)
		return nil, s.late
	}
	return s.world.Run(ctx, in, name, args...)
}

// The pods stand still already, and their clients wait. A program that writes without end must not make
// that longer.
func TestTheFirstWriteIsNotWaitedForWithoutEnd(t *testing.T) {
	old := headStart
	headStart = 20 * time.Millisecond
	defer func() { headStart = old }()
	w := newWorld(t)
	s := slowDisk{w, nil}
	ended := make(chan error, 1)
	go func() {
		_, err := Make(t.Context(), s, w.root)
		ended <- err
	}()
	select {
	case err := <-ended:
		if err != nil || w.events[len(w.events)-1] != "sync (all frozen)" {
			t.Errorf("%v %q", err, w.events)
		}
	case <-time.After(10 * time.Second):
		t.Fatal("it still waits for the first write")
	}
}

// The first write hears of the error when everything goes on already, and the second one does not: the
// kernel tells it only once.
func TestAWriteErrorThatComesLateStopsTheJump(t *testing.T) {
	old := headStart
	headStart = 20 * time.Millisecond
	defer func() { headStart = old }()
	w := newWorld(t)
	if _, err := Make(t.Context(), slowDisk{w, boom}, w.root); !errors.Is(err, boom) || !strings.Contains(Unwritten(w.root), "boom") {
		t.Errorf("%v, remembered %q", err, Unwritten(w.root))
	}
	w.asBefore("after the late error")
	// Something else failed first. If the tool ended now, nobody would ever hear of the error.
	w = newWorld(t)
	w.fail = "mount -o remount,rw,nosuid"
	if _, err := Make(t.Context(), lateDisk{w}, w.root); err == nil || !strings.Contains(Unwritten(w.root), "write everything on") {
		t.Errorf("%v, remembered %q", err, Unwritten(w.root))
	}
}

// lateDisk says that a write failed when the tool is two steps further.
type lateDisk struct{ *world }

func (l lateDisk) Run(ctx context.Context, in []byte, name string, args ...string) ([]byte, error) {
	if name == "sync" {
		time.Sleep(100 * time.Millisecond)
		return nil, boom
	}
	return l.world.Run(ctx, in, name, args...)
}

// A sync that is killed may take the only word of an error with it.
func TestACancelWaitsForTheWrite(t *testing.T) {
	w := newWorld(t)
	ctx, cancel := context.WithCancel(t.Context())
	if _, err := Make(ctx, cancelled{w, cancel}, w.root); !errors.Is(err, boom) || !strings.Contains(Unwritten(w.root), "boom") {
		t.Errorf("%v, remembered %q", err, Unwritten(w.root))
	}
}

// cancelled: the cancel comes in the middle of a write, and a moment later the disk says no.
type cancelled struct {
	*world
	cancel context.CancelFunc
}

func (c cancelled) Run(ctx context.Context, in []byte, name string, args ...string) ([]byte, error) {
	if name != "sync" {
		return c.world.Run(ctx, in, name, args...)
	}
	c.cancel()
	if ctx.Err() != nil {
		return nil, ctx.Err()
	}
	return nil, boom
}

// A mount that is gone, or hidden by another one, is no broken disk.
func TestAMountThatCannotBeReached(t *testing.T) {
	w := newWorld(t)
	if err := os.RemoveAll(w.file("data")); err != nil {
		t.Fatal(err)
	}
	if _, err := Make(t.Context(), w, w.root); err == nil || !strings.Contains(err.Error(), "/data") || Unwritten(w.root) != "" {
		t.Errorf("%v, remembered %q", err, Unwritten(w.root))
	}
	w = newWorld(t)
	w.put("proc/self/mountinfo", "9 1 0:2 / /gone rw - btrfs /dev/vdb rw\n"+mounts)
	if _, err := Make(t.Context(), w, w.root); err != nil || !slices.Contains(w.events, "sync -f /data") {
		t.Errorf("the same disk is mounted at a second place: %v, %q", err, w.events)
	}
	// "sync -f /data" would write out the one on top.
	w = newWorld(t)
	w.put("proc/self/mountinfo", mounts+"10 3 8:9 / /data rw - ext4 /dev/vde rw\n")
	if _, err := Make(t.Context(), w, w.root); err == nil || !strings.Contains(err.Error(), "0:2 is hidden below 8:9") || Unwritten(w.root) != "" {
		t.Errorf("%v, remembered %q", err, Unwritten(w.root))
	}
}

func TestDeviceOf(t *testing.T) {
	const fdinfo = "pos:\t0\nflags:\t0104000\nmnt_id:\t3\nino:\t256\n"
	if got, err := deviceOf(fdinfo, "33 1 0:9 / /x rw - a b rw\n"+mounts); err != nil || got != "0:2" {
		t.Errorf("%q %v", got, err)
	}
	for _, wrong := range []string{"", "pos:\t0\n", "mnt_id:\t99\n", "mnt_id:\n"} {
		if got, err := deviceOf(wrong, mounts); err == nil {
			t.Errorf("%q: %q", wrong, got)
		}
	}
}
