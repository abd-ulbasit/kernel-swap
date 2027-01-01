package main

import (
	"bytes"
	"context"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/abd-ulbasit/kernel-swap/internal/facts"
	"github.com/abd-ulbasit/kernel-swap/internal/run"
)

// If the early unit failed, clients reach a kernel that has no socket for them yet, and it cuts their
// connections off. Reading the plan takes long, so the block comes before it. And nobody may say
// that all went well.
func TestTrafficThatWasOpenAfterTheJumpIsAFault(t *testing.T) {
	f := newFake()
	f.images = true // and nothing is held
	var out bytes.Buffer
	if code := bootSteps(context.Background(), f, &out); code != 0 {
		t.Errorf("exit code %d, but the pods can be reached now", code)
	}
	if slices.Index(f.events, "Hold") > slices.Index(f.events, "OpenPlan") {
		t.Errorf("still open while the plan is read: %v", f.events)
	}
	r := f.results[0]
	if r.Done || r.Outcome == "ok" || !strings.Contains(r.Outcome, "was not blocked") || !strings.Contains(out.String(), "was not blocked") {
		t.Errorf("%+v, %q", r, out.String())
	}
	if f.has("Abort") || !f.restored {
		t.Errorf("the pods' memory is still good: %v", f.events)
	}
}

// Without the block a client would meet pods that are half back.
func TestNothingIsRestoredIfTrafficCannotBeBlocked(t *testing.T) {
	for _, panics := range []bool{false, true} {
		f := newFake()
		f.fail, f.panics = "Hold", panics
		out := doBoot(t, f)
		if f.has("Restore") || f.images || f.held || !strings.Contains(out, "nothing to restore") {
			t.Errorf("panic=%v: %v, %q", panics, f.events, out)
		}
	}
}

// All programs of all pods can die in their first moment. Then the memory is lost, and "ok" alone would
// hide it.
func TestTheOutcomeCountsProgramsThatEnded(t *testing.T) {
	f := newFake()
	f.before = facts.Facts{"a": "1"}
	f.after = facts.Facts{"a": "1", "pod/default/web/container/app/ended": "c1", "pod/default/web/container/side/ended": "c2"}
	doBoot(t, f)
	if got := f.results[0].Outcome; got != "ok, but 2 of the programs ended right after the restore" {
		t.Errorf("%q", got)
	}
	if f.has("Abort") || !f.has("MarkDone") {
		t.Errorf("a Job may end at any time: %v", f.events)
	}
}

func TestHeldAndAfterJump(t *testing.T) {
	m, f := newReal(t)
	f.Answer("nft list table inet kernel_swap_hold", []byte("table inet kernel_swap_hold {}"), nil)
	if !m.Held(t.Context()) {
		t.Error("the table is there")
	}
	f = &run.Fake{}
	f.Answer("nft list table inet kernel_swap_hold", nil, boom)
	m.r = f
	if m.Held(t.Context()) {
		t.Error("the table is not there")
	}
	for line, want := range map[string]bool{"root=/dev/vda ro\n": false, "root=/dev/vda kernelswap.id=ab ro\n": true, "": false} {
		put(t, m.l.Path("/proc/cmdline"), line)
		if m.AfterJump() != want {
			t.Errorf("%q: %v", line, !want)
		}
	}
}

// After the jump there is no second chance: another kernel-swap that is busy for a moment must not
// cost all pods their memory.
func TestBootWaitsForTheLock(t *testing.T) {
	m, f := newReal(t)
	unlock, err := m.lock()
	must(t, err)
	time.AfterFunc(200*time.Millisecond, unlock)
	var out bytes.Buffer
	change(t.Context(), m, arguments{name: "boot"}, &out)
	if strings.Contains(out.String(), errBusy.Error()) || len(f.Calls()) == 0 {
		t.Errorf("%q, %q", out.String(), lines(f))
	}
	// Only the boot waits. A person who starts a second swap should hear it at once.
	unlock, err = m.lock()
	must(t, err)
	defer unlock()
	began := time.Now()
	if change(t.Context(), m, arguments{name: "swap", to: "x"}, &out); time.Since(began) > time.Second || !strings.Contains(out.String(), errBusy.Error()) {
		t.Errorf("after %s: %q", time.Since(began), out.String())
	}
	m.patience = 50 * time.Millisecond
	out.Reset()
	if code := change(t.Context(), m, arguments{name: "boot"}, &out); code != 1 || !strings.Contains(out.String(), errBusy.Error()) {
		t.Errorf("it waited for ever, or said nothing: %d %q", code, out.String())
	}
}

// At the boot after a jump the note is only read. A disk that cannot be written then must not cost the
// pods anything.
func TestHoldWritesTheNoteOnlyForANewPort(t *testing.T) {
	m, f := newReal(t)
	m.sshPort = 2222
	must(t, m.Hold(t.Context()))
	later := newMachine(m.l, f, &bytes.Buffer{})
	later.logDir = m.logDir
	note := m.logDir + "/ssh-port"
	put(t, note, "2222 \n") // the same port in other words: a write would show
	must(t, later.Hold(t.Context()))
	if got := get(note); got != "2222 \n" {
		t.Errorf("written again: %q", got)
	}
}
