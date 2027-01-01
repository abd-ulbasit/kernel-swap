package patient

import (
	"context"
	"errors"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"github.com/abd-ulbasit/kernel-swap/internal/node"
)

var boom = errors.New("boom")

// The clock in these tests is a pretended one, so the real limits are used and take no time.
func TestADiskThatIsDead(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		answers := make(chan struct{})
		defer close(answers) // or the clock could not stop
		given := make(chan context.Context, 1)
		start := time.Now()
		err := Work{What: "seal", Silence: 2 * time.Minute, Moved: func() uint64 { return 7 }}.Do(t.Context(), func(ctx context.Context, _ func()) error {
			given <- ctx
			<-answers
			return nil
		})
		if !errors.Is(err, ErrNoAnswer) || !strings.Contains(err.Error(), "seal") || !strings.Contains(err.Error(), "2m0s") {
			t.Errorf("got %v", err)
		}
		if took := time.Since(start); took < 2*time.Minute || took > 2*time.Minute+2*time.Second {
			t.Errorf("it took %s to give up", took)
		}
		if (<-given).Err() == nil {
			t.Error("the work was not told that nobody waits for it any more: if the disk comes back, it goes on")
		}
	})
}

// Two swaps under load waited 50 and 59 s here, and a larger pod on a slower disk may wait for an hour.
func TestADiskThatIsOnlySlow(t *testing.T) {
	for name, signs := range map[string]struct{ disk, work bool }{"the disk moves": {disk: true}, "the work itself moves": {work: true}} {
		t.Run(name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				start := time.Now()
				moved := func() uint64 { return 7 }
				if signs.disk {
					moved = func() uint64 { return uint64(time.Since(start) / (100 * time.Second)) } // one answer in 100 s
				}
				err := Work{What: "seal", Silence: 2 * time.Minute, Moved: moved}.Do(t.Context(), func(_ context.Context, beat func()) error {
					for range 36 {
						time.Sleep(100 * time.Second)
						if signs.work {
							beat()
						}
					}
					return boom
				})
				if err != boom || time.Since(start) != time.Hour {
					t.Errorf("after %s: %v", time.Since(start), err)
				}
			})
		})
	}
}

// Not known is not the same as dead, so then there is more time.
func TestADiskWithoutACount(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		start := time.Now()
		err := Work{What: "seal", Silence: 2 * time.Minute}.Do(t.Context(), func(context.Context, func()) error {
			time.Sleep(9 * time.Minute)
			return nil
		})
		if err != nil || time.Since(start) != 9*time.Minute {
			t.Errorf("after %s: %v", time.Since(start), err)
		}
		answers := make(chan struct{})
		defer close(answers)
		start = time.Now()
		err = Work{What: "seal", Silence: 2 * time.Minute}.Do(t.Context(), func(context.Context, func()) error { <-answers; return nil })
		if took := time.Since(start); !errors.Is(err, ErrNoAnswer) || took < 10*time.Minute || took > 11*time.Minute {
			t.Errorf("after %s: %v", took, err)
		}
	})
}

func TestACancelWaitsOnlyALittle(t *testing.T) {
	for _, ends := range []bool{true, false} {
		synctest.Test(t, func(t *testing.T) {
			ctx, cancel := context.WithCancel(t.Context())
			answers := make(chan struct{})
			defer close(answers)
			go func() { time.Sleep(30 * time.Second); cancel() }()
			start, moves := time.Now(), uint64(0)
			err := Work{What: "seal", Silence: 2 * time.Minute, Moved: func() uint64 { moves++; return moves }}.Do(ctx, func(ctx context.Context, _ func()) error {
				if ends {
					<-ctx.Done()
					time.Sleep(3 * time.Second)
					return boom
				}
				<-answers
				return nil
			})
			took := time.Since(start)
			if ends && (err != boom || took != 33*time.Second) {
				t.Errorf("after %s: %v", took, err)
			}
			if !ends && (!errors.Is(err, context.Canceled) || !errors.Is(err, ErrNoAnswer) || took != 40*time.Second) {
				t.Errorf("after %s: %v", took, err)
			}
		})
	}
}

// Outside its goroutine nobody can catch a panic, and then nobody would wake the pods.
func TestAPanicIsAnError(t *testing.T) {
	err := Work{What: "seal", Silence: time.Minute}.Do(t.Context(), func(context.Context, func()) error { panic("our own fault") })
	if err == nil || !strings.Contains(err.Error(), "our own fault") {
		t.Errorf("got %v", err)
	}
}

func TestWhatTheWorkSaysComesBack(t *testing.T) {
	for _, want := range []error{nil, boom} {
		if err := (Work{What: "seal", Silence: time.Minute}).Do(t.Context(), func(context.Context, func()) error { return want }); err != want {
			t.Errorf("got %v, want %v", err, want)
		}
	}
}

// To find the disk the folder is looked up, and that may need the same disk.
func TestTheSearchForTheDiskHangs(t *testing.T) {
	old := findDisk
	defer func() { findDisk = old }()
	synctest.Test(t, func(t *testing.T) {
		answers := make(chan struct{})
		defer close(answers)
		findDisk = func(node.Layout, string) (func() uint64, error) { <-answers; return nil, nil }
		start := time.Now()
		err := Ask(t.Context(), node.Layout{}, "/x", "seal", 2*time.Minute, func(context.Context, func()) error { t.Error("it began"); return nil })
		if took := time.Since(start); !errors.Is(err, ErrNoAnswer) || took > 2*time.Minute+2*time.Second {
			t.Errorf("after %s: %v", took, err)
		}
	})
}
