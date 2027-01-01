package plan

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"testing"
)

// When the disk does not answer for too long, the swap goes back without waiting for Seal. If the disk
// comes back later, the pods run again, and a plan that appears now would hold memory that is too old.
func TestSealStopsWhenNobodyWaitsAnyMore(t *testing.T) {
	var all []string
	t.Run("to the end", func(t *testing.T) {
		dir := images(t)
		r := spy(t, dir, 0)
		if err := Seal(t.Context(), dir, newPlan(), func() {}); err != nil {
			t.Fatal(err)
		}
		all = r.steps
	})
	for at, step := range all {
		t.Run(fmt.Sprint(at, " ", step), func(t *testing.T) {
			dir := images(t)
			ctx, cancel := context.WithCancel(t.Context())
			r := spy(t, dir, 0)
			r.after = func(n int) {
				if n == at {
					cancel()
				}
			}
			p := newPlan()
			err := Seal(ctx, dir, p, func() {})
			_, missing := os.Lstat(filepath.Join(dir, planName))
			if at >= len(all)-2 { // the plan is in place, so it has to be finished
				if err != nil || missing != nil || len(r.steps) != len(all) {
					t.Errorf("got %v, plan.json: %v, steps %q", err, missing, r.steps)
				}
				return
			}
			if !errors.Is(err, context.Canceled) || missing == nil || len(r.steps) != at+1 {
				t.Errorf("got %v, plan.json: %v, and then came %q", err, missing, r.steps[at+1:])
			}
		})
	}
}

// A file as large as the memory of a big pod takes minutes to read. While that goes on, it is no standstill.
func TestSealSaysThatItGetsOn(t *testing.T) {
	dir := images(t)
	big := filepath.Join(dir, "pages-2.img")
	if err := os.WriteFile(big, make([]byte, 5<<20), 0o600); err != nil {
		t.Fatal(err)
	}
	beats, seen := 0, []int{}
	r := spy(t, dir, 0)
	r.after = func(int) { seen = append(seen, beats) }
	if err := Seal(t.Context(), dir, newPlan(), func() { beats++ }); err != nil {
		t.Fatal(err)
	}
	if few := 7 + 5; beats < few || beats > 1000 {
		t.Errorf("%d signs of life, want at least %d: one for each file and for each MiB", beats, few)
	}
	for i := 1; i < len(seen)-3; i++ { // the last four steps write the plan itself
		if seen[i] == seen[i-1] {
			t.Errorf("no sign of life between %q and %q", r.steps[i-1], r.steps[i])
		}
	}
}
