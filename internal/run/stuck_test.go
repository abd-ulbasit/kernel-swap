package run

import (
	"context"
	"errors"
	"os/exec"
	"strings"
	"testing"
	"testing/synctest"
	"time"
)

// A process that waits for a dead disk does not end, not even by kill -9. No test can make one, so here
// Run of the library is replaced by one that comes back only when the disk answers.
func TestACommandThatCannotBeKilled(t *testing.T) {
	for name, cancelled := range map[string]bool{"its time is over": false, "somebody pressed Ctrl-C": true} {
		t.Run(name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				answers := make(chan struct{})
				defer func(old func(*exec.Cmd) error) { runIt = old }(runIt)
				runIt = func(c *exec.Cmd) error { c.Stdout.Write([]byte("half")); <-answers; return nil }
				defer close(answers)
				ctx, cancel := context.WithCancel(t.Context())
				defer cancel()
				if cancelled {
					go func() { time.Sleep(time.Minute); cancel() }()
				}
				start := time.Now()
				out, err := Real{Limit: 10 * time.Minute}.Run(ctx, nil, "sync", "-f", "/data")
				want := 10*time.Minute + 30*time.Second
				if cancelled {
					want = 90 * time.Second
				}
				if took := time.Since(start); took != want {
					t.Errorf("it took %s, want %s", took, want)
				}
				if out != nil {
					t.Errorf("it may still write there, and we read it: %q", out)
				}
				if err == nil || !strings.Contains(err.Error(), "sync -f /data") || !strings.Contains(err.Error(), "cannot be killed") {
					t.Errorf("got %v", err)
				}
				if errors.Is(err, context.Canceled) != cancelled || errors.Is(err, context.DeadlineExceeded) == cancelled {
					t.Errorf("the reason is missing: %v", err)
				}
			})
		})
	}
}

// Slow to die is not the same as never.
func TestACommandThatDiesLate(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		defer func(old func(*exec.Cmd) error) { runIt = old }(runIt)
		runIt = func(*exec.Cmd) error { time.Sleep(25 * time.Second); return errors.New("signal: killed") }
		_, err := Real{Limit: time.Second}.Run(t.Context(), nil, "true")
		if err == nil || strings.Contains(err.Error(), "cannot be killed") || !strings.Contains(err.Error(), "signal: killed") {
			t.Errorf("got %v", err)
		}
	})
}
