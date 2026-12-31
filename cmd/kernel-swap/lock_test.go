package main

import (
	"context"
	"errors"
	"io"
	"path/filepath"
	"testing"

	"github.com/abd-ulbasit/kernel-swap/internal/run"
)

// whileLocked looks at the lock each time a command runs.
type whileLocked struct {
	run.Runner
	t *testing.T
	m *real
}

func (w whileLocked) Run(ctx context.Context, stdin []byte, name string, args ...string) ([]byte, error) {
	if unlock, err := w.m.lock(); !errors.Is(err, errBusy) {
		w.t.Errorf("%s %v runs while another kernel-swap could start: %v", name, args, err)
		if err == nil {
			unlock()
		}
	}
	return w.Runner.Run(ctx, stdin, name, args...)
}

// The lock must last as long as the work, not only until it is taken.
func TestLockIsHeldWhileWorking(t *testing.T) {
	for _, name := range []string{"prepare", "discard"} {
		m, f := newReal(t)
		m.r = whileLocked{f, t, m}
		change(t.Context(), m, arguments{name: name}, io.Discard)
		if len(f.Calls()) == 0 {
			t.Errorf("%s ran no command", name)
		}
	}
}

func TestDiscardLeavesTheImagesOfAnotherAtWork(t *testing.T) {
	m, _ := newReal(t)
	put(t, filepath.Join(m.dir, ".kernel-swap"), "")
	unlock, err := m.lock()
	must(t, err)
	defer unlock()
	change(t.Context(), m, arguments{name: "discard"}, io.Discard)
	if !m.HasImages() {
		t.Error("discard deleted the images of a swap at work")
	}
}
