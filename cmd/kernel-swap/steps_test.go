package main

import (
	"bytes"
	"context"
	"os"
	"slices"
	"strings"
	"testing"

	"github.com/abd-ulbasit/kernel-swap/internal/restore"
)

func wantTrace(t *testing.T, f *fake, want string) {
	t.Helper()
	got := strings.Join(f.trace, "\n")
	if got != strings.TrimSpace(want) {
		t.Errorf("got:\n%s", got)
	}
}

// The power cut test cuts when it sees a step's line, so the line must come before the work.
func TestEachStepIsLoggedBeforeItsWork(t *testing.T) {
	f := newFake()
	doSwap(f, false)
	wantTrace(t, f, `
step check
ReadNode
MachineReasons
Verdicts
Kernel
step note
Record
step weights
FixWeights
WaitWeights
step images
NewImages
step load
LoadKernel
step begin-work
BeginWork
step stop-k3s
StopK3s
step hold
Hold
step reread
ReadNode#2
MachineReasons#2
Verdicts#2
step facts
Facts
step save
Save
step seal
Seal
Room
step jump
Jump`)
	f = newFake()
	doBoot(t, f)
	wantTrace(t, f, `
step boot-hold
Hold
step read-plan
OpenPlan
step mark-used
MarkUsed
BeginWork
Restore
step compare
ReadRestored
Facts
step end-work
EndWork
step wait-address
WaitAddress
step open
Unhold
step nudge
Nudge
step mark-done
MarkDone
step delete
DropImages
step record
Record
step close-pipes
CloseShims`)
}

// documented reads the list of step names from the code map.
func documented(t *testing.T) []string {
	t.Helper()
	data, err := os.ReadFile("../../docs/CODE.md")
	if err != nil {
		t.Fatal(err)
	}
	_, rest, found := strings.Cut(string(data), "```steps\n")
	list, _, closed := strings.Cut(rest, "```")
	if !found || !closed {
		t.Fatal("docs/CODE.md has no steps block")
	}
	return strings.Fields(list)
}

func TestStepNamesAreTheDocumentedOnes(t *testing.T) {
	logged := append(restore.StepNames(), "early-hold")
	run := func(do func(f *fake)) {
		f := newFake()
		do(f)
		for _, line := range f.trace {
			if name, ok := strings.CutPrefix(line, "step "); ok {
				logged = append(logged, name)
			}
		}
	}
	for _, fail := range []string{"", "Jump"} {
		run(func(f *fake) { f.fail = fail; doSwap(f, false) })
	}
	run(func(f *fake) { doSwap(f, true) })
	run(func(f *fake) { f.k3sRan = true; bootSteps(context.Background(), f, &bytes.Buffer{}) })
	run(func(f *fake) { discard(context.Background(), f, true, &bytes.Buffer{}) })
	run(func(f *fake) { f.work = saving; discard(context.Background(), f, true, &bytes.Buffer{}) })
	run(func(f *fake) { f.work = restoring; discard(context.Background(), f, true, &bytes.Buffer{}) })
	logged = append(logged, "hold-off")
	for _, fail := range []string{"", "Restore"} {
		run(func(f *fake) { f.fail = fail; bootSteps(context.Background(), f, &bytes.Buffer{}) })
	}
	slices.Sort(logged)
	logged = slices.Compact(logged)
	want := documented(t)
	slices.Sort(want)
	if !slices.Equal(logged, want) {
		t.Errorf("code: %q\ndocs: %q", logged, want)
	}
	// One word names one step, also between restore and the rest.
	if len(slices.Compact(slices.Clone(want))) != len(want) {
		t.Errorf("a name is there twice: %q", want)
	}
	for _, name := range restore.StepNames() {
		if slices.Contains([]string{"check", "note", "discard", "hold", "facts", "save", "compare", "open", "early-hold"}, name) {
			t.Errorf("restore uses the name %q of another step", name)
		}
	}
}
