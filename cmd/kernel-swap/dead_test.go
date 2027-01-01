package main

import (
	"bytes"
	"context"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"github.com/abd-ulbasit/kernel-swap/internal/node"
	"github.com/abd-ulbasit/kernel-swap/internal/patient"
	"github.com/abd-ulbasit/kernel-swap/internal/plan"
	"github.com/abd-ulbasit/kernel-swap/internal/run"
)

// dead makes the disk with the images and the log one that answers nothing until the returned function
// is called. The clock of these tests is a pretended one, so the real limits are checked.
func dead(t *testing.T, m *real) (answer func()) {
	put(t, m.l.Path("/proc/self/mountinfo"), "20 1 0:20 / / rw - ext4 /dev/vda rw\n")
	put(t, m.l.Path("/sys/class/block/vda/stat"), "1 0 0 0 1 0 0 0 9 99 99 0 0 0 0 0 0\n")
	must(t, os.MkdirAll(m.dir, 0o700))
	answers := make(chan struct{})
	oldLog, oldSeal, oldDiscard, oldReplace, oldRoom := syncLog, sealPlan, discardPlan, replace, room
	syncLog = func(f *os.File) error { <-answers; return oldLog(f) }
	sealPlan = func(ctx context.Context, _ string, _ *plan.Plan, _ func()) error { <-answers; return ctx.Err() }
	discardPlan = func(dir string) error { <-answers; return oldDiscard(dir) }
	replace = func(file string, data []byte) error { <-answers; return oldReplace(file, data) }
	room = func(l node.Layout, n node.Node, dir string) error { <-answers; return oldRoom(l, n, dir) }
	done := false
	answer = func() {
		if !done {
			done = true
			close(answers)
			synctest.Wait()
			syncLog, sealPlan, discardPlan, replace, room = oldLog, oldSeal, oldDiscard, oldReplace, oldRoom
		}
	}
	return answer
}

func took(t *testing.T, what string, least, most time.Duration, do func()) {
	t.Helper()
	start := time.Now()
	do()
	if d := time.Since(start); d < least || d > most {
		t.Errorf("%s took %s, want %s to %s", what, d, least, most)
	}
}

// The pods may stand still while a line is written. It may not hold them for ever, nor each line anew.
func TestALogOnADeadDisk(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		m, _ := newReal(t)
		answer := dead(t, m)
		defer answer()
		took(t, "the first line", 10*time.Second, 10*time.Second, func() { m.Log("one") })
		took(t, "three more", 0, 0, func() { m.Log("two"); m.Log("three"); m.Log("four") })
		if said := m.out.(*bytes.Buffer).String(); strings.Count(said, "log") != 1 || !strings.Contains(said, "no answer") {
			t.Errorf("a person should hear of it once: %q", said)
		}
		answer()
		took(t, "a line on a disk that is back", 0, 0, func() { m.Log("five") })
		var words []string
		for line := range strings.Lines(get(filepath.Join(m.logDir, "log.txt"))) {
			words = append(words, strings.Fields(line)[1])
		}
		if want := []string{"one", "two", "three", "four", "five"}; !slices.Equal(words, want) {
			t.Errorf("the log holds %q, want %q", words, want)
		}
	})
}

// A line that arrives in the middle of the jump is a write in the middle of the jump, see internal/quiet.
func TestNoJumpWithALineUnderWay(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		m, f := newReal(t)
		answer := dead(t, m)
		defer answer()
		m.Log("step jump")
		var err error
		took(t, "the jump", 2*time.Minute, 2*time.Minute+2*time.Second, func() { err = m.Jump(t.Context()) })
		if !errors.Is(err, patient.ErrNoAnswer) || len(f.Calls()) != 0 {
			t.Errorf("got %v after %q", err, lines(f))
		}
		took(t, "the line that says so", 0, 0, func() { m.Log("failed at jump") })
	})
}

func TestSealOnADeadDisk(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		m, _ := newReal(t)
		defer dead(t, m)()
		var err error
		took(t, "seal", 2*time.Minute, 2*time.Minute+2*time.Second, func() { err = m.Seal(t.Context(), &plan.Plan{}) })
		if !errors.Is(err, patient.ErrNoAnswer) {
			t.Errorf("got %v", err)
		}
		ctx, cancel := context.WithCancel(t.Context())
		go func() { time.Sleep(time.Second); cancel() }()
		took(t, "Ctrl-C in seal", 11*time.Second, 11*time.Second, func() { err = m.Seal(ctx, &plan.Plan{}) })
		if !errors.Is(err, context.Canceled) {
			t.Errorf("got %v", err)
		}
	})
}

// Nobody counts what a ZFS pool answers. Then there is more time, and the error says why.
func TestSealOnADiskThatIsNotKnown(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		m, _ := newReal(t)
		defer dead(t, m)()
		put(t, m.l.Path("/proc/self/mountinfo"), "20 1 0:20 / / rw - zfs tank/root rw\n")
		var err error
		took(t, "seal", 10*time.Minute, 10*time.Minute+2*time.Second, func() { err = m.Seal(t.Context(), &plan.Plan{}) })
		if !errors.Is(err, patient.ErrNoAnswer) || !strings.Contains(err.Error(), "tank/root") {
			t.Errorf("got %v", err)
		}
	})
}

func TestRoomOnADeadDisk(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		m, _ := newReal(t)
		defer dead(t, m)()
		var err error
		took(t, "room", 2*time.Minute, 2*time.Minute+2*time.Second, func() { err = m.Room(t.Context(), node.Node{}) })
		if !errors.Is(err, patient.ErrNoAnswer) {
			t.Errorf("got %v", err)
		}
	})
}

func TestALogThatCannotBeWrittenIsTold(t *testing.T) {
	m, _ := newReal(t)
	put(t, m.logDir, "a file where the folder should be")
	m.Log("one")
	if said := m.out.(*bytes.Buffer).String(); !strings.Contains(said, "cannot write the log") || !strings.Contains(said, "one") {
		t.Errorf("a person was told %q", said)
	}
}

// The same disk, but it answers one request in a minute and a half. Under load a good swap waited 59 s.
func TestSealOnASlowDisk(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		m, _ := newReal(t)
		defer dead(t, m)()
		sealPlan = func(context.Context, string, *plan.Plan, func()) error {
			for i := range 20 {
				time.Sleep(90 * time.Second)
				put(t, m.l.Path("/sys/class/block/vda/stat"), "1 0 0 0 "+strings.Repeat("1", i+2)+" 0 0 0 9 99 99 0 0 0 0 0 0\n")
			}
			return nil
		}
		took(t, "seal", 30*time.Minute, 30*time.Minute, func() { must(t, m.Seal(t.Context(), &plan.Plan{})) })
	})
}

// With the kernel unloaded nothing can start the old memory any more, so the pods need not wait long
// for the plan. Otherwise the plan is all there is, and they have to.
func TestDiscardOnADeadDisk(t *testing.T) {
	for only, want := range map[bool]time.Duration{false: 10 * time.Second, true: 2 * time.Minute} {
		synctest.Test(t, func(t *testing.T) {
			m, _ := newReal(t)
			defer dead(t, m)()
			var err error
			took(t, "discard", want, want+2*time.Second, func() { err = m.DiscardPlan(only) })
			if !errors.Is(err, patient.ErrNoAnswer) {
				t.Errorf("got %v", err)
			}
		})
	}
}

// Traffic is blocked already when the port is written down.
func TestHoldOnADeadDisk(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		m, _ := newReal(t)
		defer dead(t, m)()
		m.sshPort = 22
		var err error
		took(t, "hold", 2*time.Minute, 2*time.Minute+2*time.Second, func() { err = m.Hold(t.Context()) })
		if !errors.Is(err, patient.ErrNoAnswer) {
			t.Errorf("got %v", err)
		}
	})
}

// This is the fault itself: the jump gave up because the disk was dead, and then the pods waited for the log
// and for the plan on the same disk, for ever.
func TestThePodsGoOnWithADeadDisk(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		m, f := newReal(t)
		f.Answer(filepath.Join(m.l.Bin(), "runc"), []byte("[]"), nil)
		must(t, m.BeginWork(saving))
		answer := dead(t, m)
		defer answer()
		var err error
		took(t, "the way back", 0, 22*time.Second, func() { err = wakePods(t.Context(), m, m.out) })
		if !errors.Is(err, patient.ErrNoAnswer) || errors.Is(err, errStuck) {
			t.Errorf("got %v", err)
		}
		if said := strings.Join(lines(f), "\n"); !strings.Contains(said, "runc") || !strings.Contains(said, "nft") {
			t.Errorf("the pods or their traffic were forgotten:\n%s", said)
		}
		if m.Work() != "" {
			t.Error("the pods run, and the next start of k3s will want to wake them again")
		}
	})
}

// If the kernel could not be unloaded, only the plan is left to be taken away.
func TestDisarmSaysWhenThePlanIsAllThereIs(t *testing.T) {
	for _, fail := range []string{"", "UnloadKernel"} {
		f := newFake()
		f.fail = fail
		disarm(f)(t.Context())
		if f.only != (fail != "") {
			t.Errorf("unload fails: %v, and the plan is all there is: %v", fail != "", f.only)
		}
		f = newFake()
		f.fail = fail
		discard(t.Context(), f, true, &bytes.Buffer{})
		if f.only != (fail != "") {
			t.Errorf("before k3s, unload fails: %v, and the plan is all there is: %v", fail != "", f.only)
		}
	}
}

// Whoever ends the tool takes the lines with it that are still on their way.
func TestTheLastLinesAreWaitedFor(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		m := newMachine(node.Layout{Root: t.TempDir()}, &run.Fake{}, &bytes.Buffer{})
		answer := dead(t, m)
		m.Log("one")
		m.Log("two")
		go func() { time.Sleep(4 * time.Second); answer() }()
		took(t, "the end", 4*time.Second, 4*time.Second, m.close)
		if got := get(filepath.Join(m.logDir, "log.txt")); strings.Count(got, "\n") != 2 {
			t.Errorf("the log holds %q", got)
		}
	})
	synctest.Test(t, func(t *testing.T) {
		m, _ := newReal(t)
		defer dead(t, m)()
		m.Log("one")
		took(t, "the end with a dead disk", 10*time.Second, 10*time.Second, m.close)
	})
}

// The same through the front door: every command waits for its lines.
func TestACommandWaitsForItsLines(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		m, _ := newReal(t)
		answer := dead(t, m)
		m.Log("one")
		go func() { time.Sleep(4 * time.Second); answer() }()
		took(t, "status", 4*time.Second, 4*time.Second, func() { runCommand(t.Context(), m, arguments{name: "status"}, &bytes.Buffer{}) })
		if got := get(filepath.Join(m.logDir, "log.txt")); !strings.Contains(got, "one") {
			t.Errorf("the log holds %q", got)
		}
	})
}

// The images may lie on a disk of their own. Then the one of the log says nothing about them.
func TestTheRightDiskIsAsked(t *testing.T) {
	for images, want := range map[bool]time.Duration{true: 5 * time.Minute, false: 2 * time.Minute} {
		synctest.Test(t, func(t *testing.T) {
			m, _ := newReal(t)
			defer dead(t, m)()
			put(t, m.l.Path("/proc/self/mountinfo"), "20 1 0:20 / / rw - ext4 /dev/vda rw\n21 20 0:21 / "+m.dir+" rw - ext4 /dev/vdb rw\n")
			put(t, m.l.Path("/sys/class/block/vdb/stat"), "1 0 0 0 1 0 0 0 0 0 0 0 0 0 0 0 0\n")
			slow := func() error {
				alive := map[bool]string{true: "vdb", false: "vda"}[images]
				for i := range 5 {
					time.Sleep(time.Minute)
					put(t, m.l.Path("/sys/class/block/"+alive+"/stat"), "1 0 0 0 "+strings.Repeat("1", i+2)+" 0 0 0 0 0 0 0 0 0 0 0 0\n")
				}
				return nil
			}
			sealPlan = func(context.Context, string, *plan.Plan, func()) error { return slow() }
			room = func(node.Layout, node.Node, string) error { return slow() }
			discardPlan = func(string) error { return slow() }
			for what, do := range map[string]func() error{
				"seal":    func() error { return m.Seal(t.Context(), &plan.Plan{}) },
				"room":    func() error { return m.Room(t.Context(), node.Node{}) },
				"discard": func() error { return m.DiscardPlan(true) },
			} {
				took(t, what, want, want+2*time.Second, func() {
					if err := do(); (err == nil) != images {
						t.Errorf("%s: %v", what, err)
					}
				})
			}
			time.Sleep(time.Hour)
		})
	}
}
