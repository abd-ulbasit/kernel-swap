package main

import (
	"bytes"
	"context"
	"strings"
	"testing"
)

// A dry run takes everything back itself. An error on that way must not end as "done".
func TestDryRunReportsWhatItCouldNotTakeBack(t *testing.T) {
	for _, step := range []string{"UnloadKernel", "DiscardPlan", "Resume"} {
		f := newFake()
		f.fail = step
		code, out := doSwap(f, true)
		if code != 1 || !strings.Contains(out, "boom") {
			t.Errorf("%s: code %d, %q", step, code, out)
		}
		asBefore(t, f, step)
	}
}

// cancelsAt cancels when the line of a step is logged, as ctrl-c at that moment would.
type cancelsAt struct {
	*fake
	line   string
	cancel context.CancelFunc
}

func (c cancelsAt) Log(format string, args ...any) {
	c.fake.Log(format, args...)
	if c.logged[len(c.logged)-1] == c.line {
		c.cancel()
	}
}

// If ctrl-c stopped the unload too, a plan that cannot be deleted would look like "stuck", and
// the user would be told to power the machine off.
func TestCancelledDryRunStillUnloadsTheKernel(t *testing.T) {
	f := newFake()
	f.fail = "DiscardPlan"
	ctx, cancel := context.WithCancel(t.Context())
	var out bytes.Buffer
	code := swap(ctx, cancelsAt{f, "step undo-load", cancel}, "7.3", true, &out)
	if code != 1 || strings.Contains(out.String(), "stay paused") {
		t.Errorf("code %d, %q", code, &out)
	}
}
