package main

import (
	"context"
	"io"
	"slices"
	"strings"
	"testing"

	"github.com/abd-ulbasit/kernel-swap/internal/facts"
)

// A loaded kernel and a sealed plan must be gone before a pod runs again: a reboot would
// otherwise bring back memory older than what the pod wrote since.
func TestKernelAndPlanGoBeforeTheResume(t *testing.T) {
	full := newFake()
	doSwap(full, false)
	for _, step := range full.events[slices.Index(full.events, "LoadKernel"):] {
		f := newFake()
		f.fail = step
		doSwap(f, false)
		unload, discard, resume := slices.Index(f.events, "UnloadKernel"), slices.Index(f.events, "DiscardPlan"), slices.Index(f.events, "Resume")
		if unload < 0 || discard < unload || resume >= 0 && resume < discard {
			t.Errorf("%s: %v", step, f.events)
		}
	}
	f := newFake()
	doSwap(f, true)
	unload, discard, resume := slices.Index(f.events, "UnloadKernel"), slices.Index(f.events, "DiscardPlan"), slices.Index(f.events, "Resume")
	if unload < 0 || discard < unload || resume < discard {
		t.Errorf("dry run: %v", f.events)
	}
}

// One of the two is enough. If both fail, the pods stay paused: paused memory cannot go stale.
func TestWayBackWhenUnloadOrDiscardFails(t *testing.T) {
	for _, one := range []string{"UnloadKernel", "DiscardPlan"} {
		f := newFake()
		f.fail, f.fail2 = "Jump", one
		doSwap(f, false)
		if f.paused || f.k3sStopped {
			t.Errorf("%s: %v", one, f.events)
		}
	}
	f := newFake()
	f.stuck = true
	code, out := doSwap(f, true)
	if code != 1 || f.has("Resume") || !f.paused || !strings.Contains(out, "stay paused") {
		t.Errorf("stuck: code %d %q %v", code, out, f.events)
	}
}

func TestSwapRecordsThatItStarted(t *testing.T) {
	f := newFake()
	doSwap(f, false)
	if len(f.results) != 1 || f.results[0].Done || f.results[0].Outcome == "ok" || f.results[0].To != "7.3" {
		t.Errorf("%+v", f.results)
	}
	f = newFake()
	f.fail = "Save"
	doSwap(f, false)
	if last, _ := f.Last(); last.Done || !strings.Contains(last.Outcome, "failed") {
		t.Errorf("%+v", last)
	}
	f = newFake()
	doSwap(f, true)
	if len(f.results) != 0 {
		t.Errorf("a dry run must keep the last result: %+v", f.results)
	}
}

func TestBootRefusesAfterK3sRan(t *testing.T) {
	f := newFake()
	f.k3sRan = true
	out := doBoot(t, f)
	if f.has("Restore") || f.has("Abort") || f.images || f.held || !f.has("DestroyImages") || !strings.Contains(out, "k3s") {
		t.Errorf("%q %v", out, f.events)
	}
}

func TestBootRetriesTheCompareNotTheRestore(t *testing.T) {
	for _, settle := range []int{2, 3} {
		f := newFake()
		f.after, f.settle = facts.Facts{"a": "2"}, settle
		out := doBoot(t, f)
		if !strings.Contains(strings.Join(f.logged, "\n"), "look 1, LOST a: 1 -> 2") {
			t.Errorf("not logged: %q", f.logged)
		}
		if f.results[0].Outcome != "ok" || count(f, "Facts") != settle || count(f, "Restore") != 1 || !strings.Contains(out, "a: 1 -> 2") {
			t.Errorf("settles at %d: %q %v", settle, out, f.events)
		}
	}
	f := newFake()
	f.after = facts.Facts{"a": "2"}
	doBoot(t, f)
	if count(f, "Facts") != 3 || count(f, "Restore") != 1 || !f.has("Abort") {
		t.Errorf("never settles: %v", f.events)
	}
	f = newFake()
	f.fail = "Facts"
	doBoot(t, f)
	if count(f, "Facts") != 2 || f.results[0].Outcome != "ok" {
		t.Errorf("one failed look: %v %+v", f.events, f.results)
	}
}

func TestBootMarksTheResultDone(t *testing.T) {
	f := newFake()
	doBoot(t, f)
	if !f.results[0].Done {
		t.Error("not done")
	}
	f = newFake()
	f.fail = "MarkDone"
	doBoot(t, f)
	if f.results[0].Done {
		t.Error("done although the mark failed")
	}
}

func TestDiscardCommand(t *testing.T) {
	f := newFake()
	f.images = true
	discard(context.Background(), f, true, io.Discard)
	if !slices.Equal(f.events, []string{"UnloadKernel", "DiscardPlan", "DestroyImages"}) {
		t.Errorf("%v", f.events)
	}
	// Another kernel-swap is at work: its images are its business.
	f = newFake()
	f.images = true
	discard(context.Background(), f, false, io.Discard)
	if !slices.Equal(f.events, []string{"UnloadKernel", "DiscardPlan"}) || !f.images {
		t.Errorf("in use: %v", f.events)
	}
	f = newFake()
	f.images, f.fail = true, "UnloadKernel"
	discard(context.Background(), f, true, io.Discard)
	if !f.has("DiscardPlan") || f.images {
		t.Errorf("went no further: %v", f.events)
	}
}

func count(f *fake, name string) int { return f.count[name] }
