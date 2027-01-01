package quiet

import (
	"context"
	"errors"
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
	if _, err := Make(ctx, w, w.root); !errors.Is(err, context.Canceled) || Unwritten(w.root) != "" {
		t.Errorf("%v, %q", err, Unwritten(w.root))
	}
}

// slowDisk never gets everything written while others go on writing.
type slowDisk struct {
	*world
	frozen chan struct{}
}

func (s slowDisk) Run(ctx context.Context, in []byte, name string, args ...string) ([]byte, error) {
	if name == "sync" && !s.allFrozen() {
		<-s.frozen
		return nil, nil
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
	s := slowDisk{w, make(chan struct{})}
	defer close(s.frozen)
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
