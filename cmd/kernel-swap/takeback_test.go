package main

import (
	"bytes"
	"context"
	"errors"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/abd-ulbasit/kernel-swap/internal/facts"
)

// killed is the machine as a "swap" leaves it that was killed with kill -9 while the pods were paused.
func killed() *fake {
	f := newFake()
	f.paused, f.held, f.k3sStopped, f.images, f.loaded, f.work = true, true, true, true, true, saving
	return f
}

// Starting k3s is what a person does then. Its drop-in runs "discard".
func TestDiscardAfterAKilledSwap(t *testing.T) {
	f := killed()
	discard(t.Context(), f, true, io.Discard)
	if f.paused || f.held || f.images || f.loaded || f.work != "" {
		t.Errorf("paused %v, held %v, images %v, loaded %v, work %q: %v", f.paused, f.held, f.images, f.loaded, f.work, f.events)
	}
	want := []string{"UnloadKernel", "DiscardPlan", "Resume", "Unhold", "EndWork"}
	if len(f.events) < 5 || !slices.Equal(f.events[:5], want) {
		t.Errorf("the pods must not write before the kernel and the plan are gone: %v", f.events)
	}
}

// Whatever cannot be taken back: the images folder holds runc's own state files, a person needs them.
func TestDiscardKeepsTheImagesOfPodsItCannotWake(t *testing.T) {
	for _, fail := range []string{"Resume", "Unhold"} {
		f := killed()
		f.fail = fail
		discard(t.Context(), f, true, io.Discard)
		if !f.images || f.work == "" || f.loaded {
			t.Errorf("%s: images %v, work %q, loaded %v", fail, f.images, f.work, f.loaded)
		}
		// k3s starts after this in any case, and the other pods have clients.
		if !f.has("Unhold") {
			t.Errorf("%s: the traffic of all pods stays blocked", fail)
		}
	}
	f := killed()
	f.stuck = true
	discard(t.Context(), f, true, io.Discard)
	if !f.paused || !f.images {
		t.Errorf("resumed although the old memory can still be started: %v", f.events)
	}
}

// A swap at work starts k3s itself on its way back. Its pods are not for "discard" to wake.
func TestDiscardLeavesALivingSwapAlone(t *testing.T) {
	f := killed()
	discard(t.Context(), f, false, io.Discard)
	if !f.paused || !f.held || !f.images || f.work != saving {
		t.Errorf("%v", f.events)
	}
}

// The boot program was killed while it restored: nobody knows how much of the pods runs.
func TestAKilledRestoreEndsInARestart(t *testing.T) {
	for name, do := range map[string]func(*fake) error{
		"hold off": func(f *fake) error { return holdOff(t.Context(), f, io.Discard) },
		"discard":  func(f *fake) error { discard(t.Context(), f, true, io.Discard); return boom },
		"boot": func(f *fake) error {
			if bootSteps(t.Context(), f, io.Discard) == 0 {
				return nil
			}
			return boom
		},
	} {
		f := newFake()
		f.held, f.images, f.work = true, true, restoring
		if err := do(f); err == nil || !f.restarted || !f.held || f.has("Unhold") || f.has("Restore") {
			t.Errorf("%s: error %v, restarted %v, held %v: %v", name, err, f.restarted, f.held, f.events)
		}
	}
}

// One process that cannot be killed is enough. Then a second database must not start beside it.
func TestPodsThatCannotBeTakenDownEndInARestart(t *testing.T) {
	f := newFake()
	f.fail, f.fail2, f.images, f.held = "Restore", "Abort", true, true
	code := bootSteps(t.Context(), f, io.Discard)
	if code == 0 || !f.restarted || f.has("Unhold") || !f.held || f.work == "" {
		t.Errorf("code %d, restarted %v, held %v, work %q: %v", code, f.restarted, f.held, f.work, f.events)
	}
	if len(f.results) != 1 || !strings.Contains(f.results[0].Outcome, "restart") || f.results[0].Done {
		t.Errorf("the result has to be written before the restart: %+v", f.results)
	}
	if slices.Index(f.events, "Record") > slices.Index(f.events, "Restart") {
		t.Errorf("%v", f.events)
	}
}

func TestHoldOffWakesPodsToo(t *testing.T) {
	f := killed()
	if err := holdOff(t.Context(), f, io.Discard); err != nil || f.paused || f.held || f.loaded {
		t.Errorf("%v: %v", err, f.events)
	}
	f = newFake()
	f.held = true
	if err := holdOff(t.Context(), f, io.Discard); err != nil || !slices.Equal(f.events, []string{"Unhold"}) {
		t.Errorf("nothing was under way: %v %v", err, f.events)
	}
}

// systemd stops the program when its time is over, or a person presses ctrl-c. Half of this work is
// worse than none.
func TestTakingBackIsNotCancelled(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	f := killed()
	if err := takeBack(ctx, f, io.Discard); err != nil || f.paused || f.held {
		t.Errorf("%v: %v", err, f.events)
	}
	f = newFake()
	f.held = true
	if err := open(ctx, f, io.Discard); err != nil || f.held {
		t.Errorf("%v: %v", err, f.events)
	}
}

func TestNoSwapOnTopOfAKilledOne(t *testing.T) {
	f := killed()
	code, out := doSwap(f, false)
	if code != 1 || !strings.Contains(out, "systemctl start k3s") || len(f.events) > 0 {
		t.Errorf("%d %q %v", code, out, f.events)
	}
}

// All clients are cut off: that is not ok, and systemd has to know it.
func TestBlockedTrafficIsNotOk(t *testing.T) {
	f := newFake()
	f.shut, f.images, f.held = true, true, true
	code := bootSteps(t.Context(), f, io.Discard)
	if r := f.results[0]; code != 1 || r.Outcome == "ok" || r.Done || count(f, "Unhold") != looks {
		t.Errorf("code %d, %+v, %v", code, r, f.events)
	}
	if f.has("Abort") || !f.restored {
		t.Errorf("good pods were taken down: %v", f.events)
	}
	var out bytes.Buffer
	if code := verify(t.Context(), f, true, &out); code == 0 {
		t.Errorf("verify ends with 0: %s", &out)
	}
	f = newFake()
	f.shut, f.images, f.held, f.fail = true, true, true, "Restore"
	if code := bootSteps(t.Context(), f, io.Discard); code != 1 {
		t.Error("blocked after the pods were taken down, and code 0")
	}
	f = newFake()
	f.shut, f.k3sRan = true, true
	if code := bootSteps(t.Context(), f, io.Discard); code != 1 {
		t.Error("blocked with nothing to restore, and code 0")
	}
	f = newFake()
	f.fail, f.held = "Unhold", true
	if code := bootSteps(t.Context(), f, io.Discard); code != 0 || !f.results[0].Done {
		t.Errorf("the second try worked: code %d, %+v", code, f.results[0])
	}
}

func TestAnotherAddressIsNotOk(t *testing.T) {
	f := newFake()
	f.fail = "WaitAddress"
	doBoot(t, f)
	if r := f.results[0]; r.Outcome == "ok" || r.Done || f.held {
		t.Errorf("held %v, %+v", f.held, r)
	}
}

// A panic outside of all steps: systemd must still open the traffic.
func TestPanicInBootIsAFailure(t *testing.T) {
	f := newFake()
	f.fail, f.panics = "OpenPlan", true
	if code := bootSteps(t.Context(), f, io.Discard); code != 1 {
		t.Errorf("code %d", code)
	}
}

func TestLockDecidesWhoMayWork(t *testing.T) {
	m, f := newReal(t)
	m.patience = time.Millisecond // for "boot", which waits
	put(t, m.l.Path(workFile), saving)
	unlock, err := m.lock()
	must(t, err)
	for _, a := range []arguments{{name: "boot"}, {name: "hold", off: true}, {name: "swap", to: "7.3"}} {
		if code := change(t.Context(), m, a, io.Discard); code != 1 || len(f.Calls()) > 0 {
			t.Errorf("%+v while another is at work: code %d, %q", a, code, lines(f))
		}
	}
	change(t.Context(), m, arguments{name: "discard"}, io.Discard)
	if m.Work() != saving {
		t.Error("discard ended the work of a living swap")
	}
	unlock()

	// The log folder cannot be used, as on a disk that became read-only. No lock, but the way back works.
	put(t, m.logDir+"x", "")
	m.logDir += "x"
	if code := change(t.Context(), m, arguments{name: "boot"}, io.Discard); code != 1 {
		t.Errorf("boot without a lock: code %d", code)
	}
	must(t, m.EndWork())
	if code := change(t.Context(), m, arguments{name: "hold", off: true}, io.Discard); code != 0 || !strings.Contains(strings.Join(lines(f), "\n"), "nft -f -") {
		t.Errorf("hold off without a lock: code %d, %q", code, lines(f))
	}
}

func TestDiscardWakesRealPods(t *testing.T) {
	m, f := newReal(t)
	put(t, filepath.Join(m.dir, ".kernel-swap"), "")
	put(t, filepath.Join(m.dir, "state/c1.json"), "original")
	state := m.l.Path("/run/containerd/runc/k8s.io/c1/state.json")
	put(t, state, "changed by save")
	must(t, os.CopyFS(m.l.Path("/"), os.DirFS("../../internal/node/testdata/tree"))) // one real node
	f.Answer(filepath.Join(m.l.Bin(), "runc"), []byte("[]"), nil)
	must(t, m.BeginWork(saving))
	change(t.Context(), m, arguments{name: "discard"}, io.Discard)
	if get(state) != "original" || m.Work() != "" || m.HasImages() {
		t.Errorf("state %q, work %q, images %v: %q", get(state), m.Work(), m.HasImages(), lines(f))
	}
}

func TestWorkMark(t *testing.T) {
	m, _ := newReal(t)
	must(t, m.EndWork()) // there is none
	for _, kind := range []string{saving, restoring} {
		must(t, m.BeginWork(kind))
		if m.Work() != kind {
			t.Errorf("%q became %q", kind, m.Work())
		}
	}
	must(t, m.EndWork())
	if m.Work() != "" {
		t.Error("still there")
	}
	// Cut short, or not readable: the worse case.
	put(t, m.l.Path(workFile), "")
	if m.Work() != restoring {
		t.Errorf("an empty mark is %q", m.Work())
	}
	must(t, m.EndWork())
	put(t, m.l.Path(workFile+"/x"), "")
	if m.Work() != restoring {
		t.Errorf("a mark that cannot be read is %q", m.Work())
	}
}

// Restart tries the soft way, then the hard one, and again.
func TestRestart(t *testing.T) {
	m, f := newReal(t)
	m.patience = time.Millisecond
	ctx, cancel := context.WithTimeout(t.Context(), 50*time.Millisecond)
	defer cancel()
	if m.Restart(ctx) == nil {
		t.Error("no error")
	}
	got := lines(f)
	if len(got) < 3 || got[0] != "systemctl reboot --force" || got[1] != "systemctl reboot --force --force" || got[2] != got[0] {
		t.Errorf("%q", got)
	}
}

// What took long to save takes long to restore, and after the jump there is no way back.
func TestRestoreHasMoreTimeThanTheSave(t *testing.T) {
	m, _ := newReal(t)
	if m.shims.Timeout <= saveLimit {
		t.Errorf("save %v, restore %v", saveLimit, m.shims.Timeout)
	}
}

// The mark says that pods may run. If it went before the restart, and the restart failed, the next
// start of k3s would find nothing to put right.
func TestTheMarkOfHalfRestoredPodsStaysUntilTheRestart(t *testing.T) {
	f := newFake()
	f.held, f.images, f.work, f.fail = true, true, restoring, "Restart"
	if err := takeBack(t.Context(), f, io.Discard); err == nil || f.work != restoring || f.has("EndWork") {
		t.Errorf("error %v, work %q: %v", err, f.work, f.events)
	}
}

func TestAMarkThatStaysIsAnError(t *testing.T) {
	f := killed()
	f.fail = "EndWork"
	if err := takeBack(t.Context(), f, io.Discard); !errors.Is(err, boom) {
		t.Errorf("the next start of k3s would take back a swap that is over, and the error is %v", err)
	}
}

// A person has to hear of it: the program may have been in the middle of something.
func TestProgramsThatEndedAreNamed(t *testing.T) {
	f := newFake()
	f.after = facts.Facts{"a": "1", "pod/default/job/container/work/ended": "77"}
	if out := doBoot(t, f); !strings.Contains(out, "pod/default/job/container/work ended by itself") || f.results[0].Outcome != "ok, but 1 of the programs ended right after the restore" {
		t.Errorf("%q, %+v", out, f.results[0])
	}
}
