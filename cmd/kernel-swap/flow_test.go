package main

import (
	"bytes"
	"context"
	"github.com/abd-ulbasit/kernel-swap/internal/node"
	"slices"
	"strings"
	"testing"

	"github.com/abd-ulbasit/kernel-swap/internal/facts"
	"github.com/abd-ulbasit/kernel-swap/internal/plan"
)

func init() { lookAgain = 0 }

func doSwap(f *fake, dry bool) (int, string) {
	var out bytes.Buffer
	code := swap(context.Background(), f, "7.3", dry, &out)
	return code, out.String()
}

var changing = []string{"FixWeights", "NewImages", "DestroyImages", "LoadKernel", "BeginWork", "StopK3s", "Hold", "Save", "Seal", "Jump"}

func untouched(t *testing.T, f *fake, when string) {
	t.Helper()
	for _, name := range changing {
		if f.has(name) {
			t.Errorf("%s: %s ran: %v", when, name, f.events)
		}
	}
}

func asBefore(t *testing.T, f *fake, when string) {
	t.Helper()
	if f.paused || f.held || f.k3sStopped || f.images || f.loaded {
		t.Errorf("%s: paused %v, held %v, k3s stopped %v, images %v, kernel loaded %v\n%v",
			when, f.paused, f.held, f.k3sStopped, f.images, f.loaded, f.events)
	}
}

func TestSwapOrder(t *testing.T) {
	f := newFake()
	code, out := doSwap(f, false)
	want := []string{"ReadNode", "MachineReasons", "Verdicts", "Kernel", "Record", "FixWeights", "WaitWeights", "NewImages", "LoadKernel", "BeginWork", "StopK3s",
		"Hold", "ReadNode#2", "MachineReasons#2", "Verdicts#2", "Facts", "Save", "Seal", "Room", "Jump"}
	if code != 0 || !slices.Equal(f.events, want) {
		t.Fatalf("code %d, %s\n%v", code, out, f.events)
	}
	p := f.sealed
	if p.ID != f.loadID || len(p.ID) != 32 || p.From != "7.2-old" || p.To != "7.3" || p.Facts["a"] != "1" || len(p.Node.Pods) != 1 || p.Created.IsZero() {
		t.Errorf("plan: %+v, loaded ID %s", p, f.loadID)
	}
}

func TestSwapFailsAtEachStep(t *testing.T) {
	full := newFake()
	doSwap(full, false)
	for _, panics := range []bool{false, true} {
		for i, step := range full.events {
			f := newFake()
			f.fail, f.panics = step, panics
			code, out := doSwap(f, false)
			if code != 1 || !strings.Contains(out, step) && !strings.Contains(out, "boom") {
				t.Errorf("%s: code %d, %q", step, code, out)
			}
			asBefore(t, f, step)
			if i < slices.Index(full.events, "FixWeights") {
				untouched(t, f, step)
			}
			if step != "Jump" && f.has("Jump") {
				t.Errorf("%s: jumped anyway", step)
			}
		}
	}
}

// A swap that stops here has not stopped k3s, so nobody is thrown out.
func TestWrongCPUNumbersStopTheSwapEarly(t *testing.T) {
	f := newFake()
	f.fail = "WaitWeights"
	if code, _ := doSwap(f, false); code != 1 || f.has("StopK3s") || f.has("StartK3s") {
		t.Errorf("code %d, %v", code, f.events)
	}
}

func TestSwapSaysTheWarnings(t *testing.T) {
	f := newFake()
	f.warnings = []string{"your login may pause"}
	if code, out := doSwap(f, false); code != 0 || !strings.Contains(out, "note: your login may pause\n") {
		t.Errorf("code %d, %q", code, out)
	}
}

// k3s's folder has a small tar that CRIU cannot use, so the system's own programs come first.
func TestSystemProgramsComeFirst(t *testing.T) {
	for _, path := range []string{"/usr/bin", ""} {
		t.Setenv("PATH", path)
		first, last := env(node.Layout{Root: "/"})[0], "/var/lib/rancher/k3s/data/current/bin"
		if !strings.HasPrefix(first, "PATH=/usr/") || !strings.HasSuffix(first, "/aux:"+last) {
			t.Errorf("PATH %q gives %s", path, first)
		}
	}
}

func TestSwapUndoOrder(t *testing.T) {
	f := newFake()
	f.fail = "Jump"
	doSwap(f, false)
	after := f.events[slices.Index(f.events, "Jump")+1:]
	want := []string{"UnloadKernel", "DiscardPlan", "Resume", "Unhold", "StartK3s", "EndWork", "DestroyImages", "Record#2"}
	if !slices.Equal(after, want) {
		t.Errorf("way back: %v", after)
	}
}

func TestSwapCancelledStillGoesBack(t *testing.T) {
	f := newFake()
	ctx, cancel := context.WithCancel(context.Background())
	f.fail, f.cancel = "Save", cancel
	if code := swap(ctx, f, "7.3", false, &bytes.Buffer{}); code != 1 {
		t.Fatal(code)
	}
	asBefore(t, f, "cancelled")
}

func TestSwapReasons(t *testing.T) {
	f := newFake()
	f.reasons = []string{"no kernel", "no criu"}
	code, out := doSwap(f, false)
	for _, want := range []string{"no kernel\n", "no criu\n", "Nothing was touched.", "reboot"} {
		if !strings.Contains(out, want) {
			t.Errorf("no %q in %q", want, out)
		}
	}
	if code != 3 {
		t.Errorf("code %d", code)
	}
	untouched(t, f, "reasons")

	// A pod may appear before k3s is stopped. The second look finds it.
	f = newFake()
	f.later = []string{"a new pod"}
	code, out = doSwap(f, false)
	if code != 1 || f.has("Save") || !strings.Contains(out, "a new pod") {
		t.Errorf("code %d, %q, %v", code, out, f.events)
	}
	asBefore(t, f, "later reasons")
}

// itself is a fact that a pod changes by going on running.
const itself = "pod/default/web/tcp/10.42.0.4:5>10.43.0.1:443"

func TestDryRunFindsALoss(t *testing.T) {
	f := newFake()
	f.after = facts.Facts{"a": "2"}
	code, out := doSwap(f, true)
	if code != 1 || !strings.Contains(out, "a: 1 -> 2") || !strings.Contains(out, "lost 1 things") {
		t.Errorf("code %d, %q", code, out)
	}
	asBefore(t, f, "a loss")
}

// A restored program goes on before anybody can look. That must not cost all pods their memory.
func TestBootAcceptsWhatPodsDoThemselves(t *testing.T) {
	f := newFake()
	f.after = facts.Facts{"a": "1", itself: "SYN-SENT"}
	doBoot(t, f)
	if r := f.results[0]; r.Outcome != "ok" || f.has("Abort") || len(r.Changes) != 1 || f.count["Facts"] != 1 {
		t.Errorf("%+v %v", r, f.events)
	}
	if !strings.Contains(strings.Join(f.logged, "\n"), "look 1, changed by itself "+itself) {
		t.Errorf("not logged: %q", f.logged)
	}
}

func TestDryRun(t *testing.T) {
	f := newFake()
	f.after = facts.Facts{"a": "1", itself: "SYN-SENT"}
	code, out := doSwap(f, true)
	if code != 0 || f.has("Jump") || !f.has("Seal") || strings.Contains(out, "SYN-SENT") || !strings.Contains(out, "1 more things changed") {
		t.Fatalf("code %d, %q, %v", code, out, f.events)
	}
	asBefore(t, f, "dry run")
	if slices.Index(f.events, "Resume") > slices.Index(f.events, "Facts#2") || slices.Index(f.events, "Facts#2") > slices.Index(f.events, "StartK3s") {
		t.Errorf("compare after the resume, before k3s starts: %v", f.events)
	}
}

func doBoot(t *testing.T, f *fake) string {
	t.Helper()
	f.images, f.held = true, true
	var out bytes.Buffer
	if code := bootSteps(context.Background(), f, &out); code != 0 {
		t.Fatalf("boot exit code %d", code)
	}
	return out.String()
}

func TestBootGood(t *testing.T) {
	f := newFake()
	doBoot(t, f)
	want := []string{"Hold", "OpenPlan", "MarkUsed", "BeginWork", "Restore", "ReadRestored", "Facts", "EndWork", "WaitAddress", "Unhold", "Nudge", "MarkDone", "DropImages", "Record", "CloseShims"}
	if !slices.Equal(f.events, want) {
		t.Fatalf("%v", f.events)
	}
	if !f.restored || f.held || f.images || f.results[0].Outcome != "ok" || f.results[0].Facts["a"] != "1" {
		t.Errorf("restored %v held %v images %v %+v", f.restored, f.held, f.images, f.results)
	}
}

func rolledBack(t *testing.T, f *fake, when string) {
	t.Helper()
	if f.restored || f.held || f.images || f.work != "" {
		t.Errorf("%s: restored %v, held %v, images %v: %v", when, f.restored, f.held, f.images, f.events)
	}
	abort, open := slices.Index(f.events, "Abort"), slices.Index(f.events, "Unhold")
	if abort < 0 || open < abort || f.has("MarkDone") || !f.has("CloseShims") {
		t.Errorf("%s: %v", when, f.events)
	}
}

func TestBootFailsAtEachStepBeforeTrafficOpens(t *testing.T) {
	for _, panics := range []bool{false, true} {
		for _, step := range []string{"BeginWork", "Restore"} {
			f := newFake()
			f.fail, f.panics = step, panics
			out := doBoot(t, f)
			rolledBack(t, f, step)
			if !strings.Contains(out, step) && !strings.Contains(out, "boom") {
				t.Errorf("%s: output %q", step, out)
			}
			if len(f.results) != 1 || f.results[0].Outcome == "ok" {
				t.Errorf("%s: results %+v", step, f.results)
			}
		}
	}
}

func TestBootDifferenceAborts(t *testing.T) {
	f := newFake()
	f.after = facts.Facts{"a": "2", "b": "new"}
	out := doBoot(t, f)
	rolledBack(t, f, "difference")
	if !strings.Contains(out, "a: 1 -> 2") || !strings.Contains(out, "b: (missing) -> new") || len(f.results[0].Changes) != 2 {
		t.Errorf("%q %+v", out, f.results)
	}
}

func TestBootCancelledStillAborts(t *testing.T) {
	f := newFake()
	f.images = true
	ctx, cancel := context.WithCancel(context.Background())
	f.fail, f.cancel = "Restore", cancel
	bootSteps(ctx, f, &bytes.Buffer{})
	rolledBack(t, f, "cancelled")
}

// After the compare passed, a failing step must not take the pods down.
func TestBootFailuresAfterAccept(t *testing.T) {
	for _, step := range []string{"EndWork", "WaitAddress", "Unhold", "Nudge", "MarkDone", "DropImages", "Record", "CloseShims"} {
		for _, panics := range []bool{false, true} {
			f := newFake()
			f.fail, f.panics = step, panics
			doBoot(t, f)
			if f.has("Abort") || f.held || !f.restored {
				t.Errorf("%s panic=%v: held %v: %v", step, panics, f.held, f.events)
			}
		}
	}
}

func TestBootWithoutAPlan(t *testing.T) {
	f := newFake()
	f.noPlan, f.normal = plan.ErrNoID, true
	doBoot(t, f)
	if !slices.Equal(f.events, []string{"OpenPlan", "DestroyImages", "Unhold"}) || f.images || f.held {
		t.Errorf("%v", f.events)
	}
	f = newFake()
	f.noPlan, f.normal = plan.ErrNone, true
	bootSteps(context.Background(), f, &bytes.Buffer{})
	if !slices.Equal(f.events, []string{"OpenPlan", "Unhold"}) {
		t.Errorf("no folder: %v", f.events)
	}
}

// If the plan cannot be marked used, it must never be restored: it could run twice.
func TestBootCannotMarkUsed(t *testing.T) {
	f := newFake()
	f.fail = "MarkUsed"
	doBoot(t, f)
	if f.has("Restore") || f.images || f.held {
		t.Errorf("%v", f.events)
	}
}

// The clients only wait longer without the nudge, so its failure must not take the pods down.
func TestBootNudge(t *testing.T) {
	f := newFake()
	f.fail = "Nudge"
	out := doBoot(t, f)
	if f.results[0].Outcome != "ok" || !f.results[0].Done || !f.has("MarkDone") || f.has("Abort") || !strings.Contains(out, "nudge failed") {
		t.Errorf("%q %v", out, f.events)
	}
	f = newFake()
	f.fail = "Restore"
	doBoot(t, f)
	if f.has("Nudge") {
		t.Error("nudged clients of pods that are gone")
	}
}
