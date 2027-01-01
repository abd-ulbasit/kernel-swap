package quiet

import (
	"context"
	"errors"
	"fmt"
	"os"
	"slices"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"github.com/abd-ulbasit/kernel-swap/internal/run"
)

// The other tests make the limits short. Here they are the real ones, and the clock is a pretended one. So
// each number below is how long the pods and all other programs would stand still.

func ticking(w *world) { wait = func(d time.Duration) { time.Sleep(d); w.step(d) } }

func TestADeadDiskHoldsTheMachineForTwoMinutesAndALittle(t *testing.T) {
	for name, at := range hangs {
		for most, counted := range map[time.Duration]bool{2*time.Minute + 11*time.Second: true, 2*time.Minute + 16*time.Second: false} {
			t.Run(fmt.Sprintf("%s, counted: %v", name, counted), func(t *testing.T) { deadDiskHolds(t, name, at, counted, most) })
		}
	}
}

func deadDiskHolds(t *testing.T, name, at string, counted bool, most time.Duration) {
	w := newWorld(t)
	if name == "the way back" {
		w.busy = []string{"0 1"}
	}
	d := w.dead(at)
	synctest.Test(t, func(t *testing.T) {
		ticking(w)
		if counted {
			for _, disk := range []string{"vda1", "vda2", "vdb", "vdc", "vdd"} {
				w.counts(disk, false)
			}
		}
		d.answers, d.stuck = make(chan struct{}), make(chan struct{})
		defer close(d.answers)
		start := time.Now()
		_, err := Make(t.Context(), d, d.root)
		if took := time.Since(start); took < 2*time.Minute || took > most {
			t.Errorf("it took %s", took)
		}
		if err == nil || !strings.Contains(err.Error(), "no answer") {
			t.Errorf("got %v", err)
		}
		<-d.stuck
	})
	d.asBefore(name)
}

// counts is a disk that says how many requests it answered. alive: it goes on answering.
func (w *world) counts(disk string, alive bool) {
	w.put("sys/class/block/"+disk+"/stat", "1 0 0 0 1 0 0 0 0 0 0 0 0 0 0 0 0\n")
	if !alive {
		return
	}
	go func() {
		for n := 2; w.t.Context().Err() == nil && n < 200; n++ {
			time.Sleep(40 * time.Second)
			w.put("sys/class/block/"+disk+"/stat", fmt.Sprintf("1 0 0 0 %d 0 0 0 1 9 9 0 0 0 0 0 0\n", n))
		}
	}()
}

// slow is a disk that needs a while for some commands. The keys are how they begin, with a $ at the end for
// the whole of one.
type slow struct {
	*world
	takes map[string]time.Duration
}

func (s slow) Run(ctx context.Context, in []byte, name string, args ...string) ([]byte, error) {
	for at, d := range s.takes {
		if strings.HasPrefix(strings.Join(append([]string{name}, args...), " ")+"$", at) {
			time.Sleep(d)
		}
	}
	return s.world.Run(ctx, in, name, args...)
}

// A slow disk is not a dead one. In the version before, each command had two minutes of its own, so what was
// good then has to stay good, also if nobody counts what the disk answers. A review found that one limit in
// seconds for all of them ended such swaps.
func TestASlowDiskIsNotADeadOne(t *testing.T) {
	for _, c := range []struct {
		each          time.Duration
		counts, alive bool
		good          bool
		least, most   time.Duration
	}{
		{70 * time.Second, false, false, true, 140 * time.Second, 150 * time.Second},
		{115 * time.Second, false, false, true, 230 * time.Second, 240 * time.Second},
		{115 * time.Second, true, false, true, 230 * time.Second, 240 * time.Second},
		{170 * time.Second, true, true, true, 340 * time.Second, 350 * time.Second}, // it was too slow before
		{170 * time.Second, true, false, false, 2 * time.Minute, 2*time.Minute + 11*time.Second},
		{170 * time.Second, false, false, false, 2 * time.Minute, 2*time.Minute + 16*time.Second},
		{time.Hour, true, true, false, 7 * time.Minute, 7*time.Minute + 11*time.Second}, // sshd is frozen too, so not for ever
	} {
		t.Run(fmt.Sprint(c), func(t *testing.T) {
			w := newWorld(t)
			synctest.Test(t, func(t *testing.T) {
				ticking(w)
				if c.counts {
					w.counts("vdb", c.alive)
				}
				start := time.Now()
				_, err := Make(t.Context(), slow{w, map[string]time.Duration{"sync -f /data": c.each}}, w.root)
				if took := time.Since(start); (err == nil) != c.good || took < c.least || took > c.most {
					t.Errorf("after %s: %v", took, err)
				}
				if (Unwritten(w.root) == "") != c.good {
					t.Errorf("the mark says %q", Unwritten(w.root))
				}
				time.Sleep(3 * time.Hour) // what was left behind comes to an end
			})
		})
	}
}

const (
	slowRemountThere = "mount -o remount,rw,nosuid,relatime,nodiscard"
	slowRemountBack  = "mount -o remount,rw,nosuid,relatime,discard=async"
)

// The same for each of the others that wait for a disk on the way there.
func TestEachOfThemMayBeSlow(t *testing.T) {
	for name, takes := range map[string]map[string]time.Duration{
		"the remount":                      {slowRemountThere: 170 * time.Second},
		"the last sync":                    {"sync$": 170 * time.Second},
		"the remount beside a slow write":  {"sync -f /data": 50 * time.Second, slowRemountThere: 30 * time.Second},
		"a slow write beside that remount": {"sync -f /data": 80 * time.Second, slowRemountThere: 30 * time.Second},
	} {
		t.Run(name, func(t *testing.T) {
			w := newWorld(t)
			synctest.Test(t, func(t *testing.T) {
				ticking(w)
				w.counts("vdb", true)
				if _, err := Make(t.Context(), slow{w, takes}, w.root); err != nil || Unwritten(w.root) != "" {
					t.Errorf("%v, and the mark says %q", err, Unwritten(w.root))
				}
				time.Sleep(3 * time.Hour)
			})
		})
	}
}

// Where nobody counts what a disk completes, only the clock is left. What was good in version 9f3f9d8 has to
// stay good. There the two minutes began when somebody waited for the command, and not when it started.
func TestWithoutACountItIsAsBefore(t *testing.T) {
	for name, takes := range map[string]map[string]time.Duration{
		"the head start is a gift":   {"sync -f /data$": 123 * time.Second},
		"and so is a remount beside": {"sync -f /data$": 150 * time.Second, slowRemountThere: 60 * time.Second},
		"each disk has its own time": {"sync -f /$": 80 * time.Second, "sync -f /data$": 80 * time.Second},
	} {
		t.Run(name, func(t *testing.T) {
			w := newWorld(t)
			synctest.Test(t, func(t *testing.T) {
				ticking(w)
				if _, err := Make(t.Context(), once{slow{w, takes}, map[string]bool{}}, w.root); err != nil || Unwritten(w.root) != "" {
					t.Errorf("%v, and the mark says %q", err, Unwritten(w.root))
				}
				time.Sleep(3 * time.Hour)
			})
		})
	}
}

// Nobody counts what the disk of the first write completes, and meanwhile the tool waits for the root disk,
// which is alive. The silence of the first one means nothing then.
func TestSilenceWithoutACountMeansNothing(t *testing.T) {
	w := newWorld(t)
	synctest.Test(t, func(t *testing.T) {
		ticking(w)
		w.counts("vda2", true)
		takes := map[string]time.Duration{"sync -f /data$": 180 * time.Second, "mount -o remount,rw,relatime,nodiscard": 150 * time.Second}
		if _, err := Make(t.Context(), once{slow{w, takes}, map[string]bool{}}, w.root); err != nil || Unwritten(w.root) != "" {
			t.Errorf("%v, and the mark says %q", err, Unwritten(w.root))
		}
		time.Sleep(3 * time.Hour)
	})
}

// once: a command is slow the first time only. Nothing is left to write the second time.
type once struct {
	slow
	done map[string]bool
}

func (o once) Run(ctx context.Context, in []byte, name string, args ...string) ([]byte, error) {
	line := strings.Join(append([]string{name}, args...), " ")
	o.mu.Lock()
	again := o.done[line]
	o.done[line] = true
	o.mu.Unlock()
	if again {
		return o.world.Run(ctx, in, name, args...)
	}
	return o.slow.Run(ctx, in, name, args...)
}

// The first write hangs on a dead disk, and meanwhile somebody waits for another one that is alive and slow.
func TestTheDeadOneIsNotTheOneThatIsWaitedFor(t *testing.T) {
	w := newWorld(t)
	d := w.dead("sync -f /quiet")
	synctest.Test(t, func(t *testing.T) {
		ticking(w)
		w.counts("vdb", true)
		w.counts("vdc", false)
		w.counts("vda2", true)
		d.answers, d.stuck = make(chan struct{}), make(chan struct{})
		start := time.Now()
		_, err := Make(t.Context(), slowRunner{d, slowRemountThere, 400 * time.Second}, d.root)
		if took := time.Since(start); err == nil || took > 2*time.Minute+15*time.Second {
			t.Errorf("after %s: %v", took, err)
		}
		close(d.answers)
		time.Sleep(3 * time.Hour)
	})
}

// slowRunner: besides the dead disk, one command needs a while.
type slowRunner struct {
	*deadDisk
	at    string
	takes time.Duration
}

func (s slowRunner) Run(ctx context.Context, in []byte, name string, args ...string) ([]byte, error) {
	if strings.HasPrefix(strings.Join(append([]string{name}, args...), " "), s.at) {
		time.Sleep(s.takes)
	}
	return s.deadDisk.Run(ctx, in, name, args...)
}

// Somebody stops the swap while a write goes on, on a disk that is only slow. The way back needs the disk
// too, and has to wait for it: if it gave up, no swap would be possible until a reboot.
func TestACancelOnASlowDisk(t *testing.T) {
	w := newWorld(t)
	synctest.Test(t, func(t *testing.T) {
		ticking(w)
		ctx, cancel := context.WithCancel(t.Context())
		w.put("sys/class/block/vdb/stat", "1 0 0 0 1 0 0 0 0 0 0 0 0 0 0 0 0\n")
		go func() {
			for n := range 100 {
				time.Sleep(5 * time.Second)
				w.put("sys/class/block/vdb/stat", fmt.Sprintf("1 0 0 0 %d 0 0 0 1 9 9 0 0 0 0 0 0\n", n+2))
				if n == 5 {
					cancel()
				}
			}
		}()
		_, err := Make(ctx, slow{w, map[string]time.Duration{"sync -f /data": 55 * time.Second, slowRemountBack: 20 * time.Second}}, w.root)
		if !errors.Is(err, context.Canceled) || strings.Contains(err.Error(), "no answer") || strings.Contains(err.Error(), "too slow") || Unwritten(w.root) != "" {
			t.Errorf("%v, and the mark says %q", err, Unwritten(w.root))
		}
		time.Sleep(3 * time.Hour)
	})
}

// The pods stand still on the way back and need no disk to go on. So it ends also if the disk answers and
// answers and the remount is never done.
func TestTheWayBackEnds(t *testing.T) {
	w := newWorld(t)
	w.busy = []string{"0 1"}
	synctest.Test(t, func(t *testing.T) {
		ticking(w)
		w.counts("vdb", true)
		start := time.Now()
		_, err := Make(t.Context(), slow{w, map[string]time.Duration{slowRemountBack: time.Hour}}, w.root)
		if took := time.Since(start); err == nil || took > 2*time.Minute+21*time.Second {
			t.Errorf("after %s: %v", took, err)
		}
		time.Sleep(3 * time.Hour)
	})
}

// The other disks go on. That is no sign of life of the one that is waited for.
func TestADeadDiskBesideALivingOne(t *testing.T) {
	for name, at := range hangs {
		t.Run(name, func(t *testing.T) {
			if name == "the last sync" {
				t.Skip("that one asks all disks")
			}
			w := newWorld(t)
			if name == "the way back" {
				w.busy = []string{"0 1"}
			}
			d := w.dead(at)
			synctest.Test(t, func(t *testing.T) {
				ticking(w)
				w.counts("vda2", true)
				w.counts("vdb", false)
				d.answers, d.stuck = make(chan struct{}), make(chan struct{})
				start := time.Now()
				_, err := Make(t.Context(), d, d.root)
				if took := time.Since(start); err == nil || took < 2*time.Minute || took > 2*time.Minute+11*time.Second {
					t.Errorf("after %s: %v", took, err)
				}
				close(d.answers)
				time.Sleep(3 * time.Hour)
			})
		})
	}
}

// Only the one that did not answer is named. When the time was over, chance decided for all the others.
func TestTheRightOneIsNamed(t *testing.T) {
	for range 20 {
		w := newWorld(t)
		d := w.dead("sync -f /data (all")
		synctest.Test(t, func(t *testing.T) {
			ticking(w)
			d.answers, d.stuck = make(chan struct{}), make(chan struct{})
			defer close(d.answers)
			_, err := Make(t.Context(), d, d.root)
			if strings.Count(err.Error(), "still no answer") != 1 || !strings.HasPrefix(Unwritten(w.root), writing) {
				t.Errorf("%v, and the mark says %q", err, Unwritten(w.root))
			}
		})
	}
}

// Seen on a real machine: the disk of the images was dead, and the root disk was fine. On the way back the
// root disk got no time at all, was called dead too, and the mark named it and not the other one.
func TestAHealthyDiskBesideADeadOneGetsAMoment(t *testing.T) {
	for name, c := range map[string]struct {
		dead string
		run  func(*deadDisk) run.Runner
	}{
		"after the dead one":  {"sync -f /data (all", func(d *deadDisk) run.Runner { return remountsToo{d, 300 * time.Millisecond} }},
		"before the dead one": {"sync -f /quiet (all", func(d *deadDisk) run.Runner { return slowRunner{d, slowRemountBack, 3 * time.Second} }},
	} {
		t.Run(name, func(t *testing.T) { healthyBesideDead(t, c.dead, c.run) })
	}
}

func healthyBesideDead(t *testing.T, dead string, runner func(*deadDisk) run.Runner) {
	w := newWorld(t)
	d := w.dead(dead)
	synctest.Test(t, func(t *testing.T) {
		ticking(w)
		d.answers, d.stuck = make(chan struct{}), make(chan struct{})
		defer close(d.answers)
		start := time.Now()
		_, err := Make(t.Context(), runner(d), d.root)
		if took := time.Since(start); took > 2*time.Minute+13*time.Second {
			t.Errorf("it took %s", took)
		}
		for what, said := range map[string]string{"the error": err.Error(), "the mark": Unwritten(w.root)} {
			if strings.Contains(said, "remount / ") || !strings.Contains(said, writing) && !strings.Contains(said, "/data") || strings.Contains(dead, "/quiet") && strings.Contains(said, "remount") {
				t.Errorf("%s names the wrong disk: %s", what, said)
			}
		}
	})
}

// The swap ended for another reason, and then the disk dies on the way back. The healthy disk after it
// gets its moment too, and the mark does not name it.
func TestAHealthyDiskAfterADeadRemount(t *testing.T) {
	w := newWorld(t)
	w.busy = []string{"0 1"}
	d := w.dead(hangs["the way back"])
	synctest.Test(t, func(t *testing.T) {
		ticking(w)
		d.answers, d.stuck = make(chan struct{}), make(chan struct{})
		defer close(d.answers)
		_, err := Make(t.Context(), remountsToo{d, 300 * time.Millisecond}, d.root)
		for what, said := range map[string]string{"the error": err.Error(), "the mark": Unwritten(w.root)} {
			if !strings.Contains(said, "/data") || strings.Contains(said, "remount / ") {
				t.Errorf("%s names the wrong disk: %s", what, said)
			}
		}
	})
}

// The way back has a context that no cancel reaches. What began before must not get that one.
func TestAJobKeepsItsContext(t *testing.T) {
	type key struct{}
	for range 200 {
		m := &maker{ctx: context.WithValue(t.Context(), key{}, "before")}
		var got any
		j := m.start("x", func(ctx context.Context, _ *job) error { got = ctx.Value(key{}); return nil })
		m.ctx = t.Context()
		<-j.done
		if got != "before" {
			t.Fatal("it got the one of the way back")
		}
	}
}

// A program that waits for the dead disk cannot be frozen. That ends the swap after a minute, and the way
// back may not wait two more for the same disk.
func TestADeadDiskThatStopsTheFreeze(t *testing.T) {
	old := freezeLimit
	freezeLimit = time.Minute // what it is outside the tests
	t.Cleanup(func() { freezeLimit = old })
	w := newWorld(t)
	w.slow = "user.slice"
	d := w.dead("sync -f /data")
	synctest.Test(t, func(t *testing.T) {
		ticking(w)
		d.answers, d.stuck = make(chan struct{}), make(chan struct{})
		defer close(d.answers)
		start := time.Now()
		_, err := Make(t.Context(), remountsToo{d, 0}, d.root)
		if took := time.Since(start); took > time.Minute+17*time.Second {
			t.Errorf("it took %s: %v", took, err)
		}
	})
}

// remountsToo: the way back of btrfs waits for the same disk. The root disk needs only a moment.
type remountsToo struct {
	*deadDisk
	root time.Duration
}

func (r remountsToo) Run(ctx context.Context, in []byte, name string, args ...string) ([]byte, error) {
	if strings.HasPrefix(strings.Join(args, " "), "-o remount,rw,nosuid,relatime,discard=async") {
		<-r.answers
	}
	if strings.Contains(strings.Join(args, " "), "-o remount,rw,relatime,discard=async") {
		time.Sleep(r.root)
	}
	return r.deadDisk.Run(ctx, in, name, args...)
}

// kill -9 can come at any moment, and then nobody writes down what the disk said. So it has to be
// written down before, and be gone only when all went well.
func TestTheMarkIsThereBeforeTheFirstWrite(t *testing.T) {
	w := newWorld(t)
	m := marked{world: w}
	back, err := Make(t.Context(), &m, w.root)
	if err != nil {
		t.Fatal(err)
	}
	if m.writes < 5 || len(m.without) != 0 {
		t.Errorf("of %d writes these ran without the mark: %q", m.writes, m.without)
	}
	if got := Unwritten(w.root); got != "" {
		t.Errorf("all went well, and the mark says %q", got)
	}
	back()
	if got := Unwritten(w.root); got != "" {
		t.Errorf("after the way back the mark says %q", got)
	}
}

type marked struct {
	*world
	writes  int
	without []string
}

func (m *marked) Run(ctx context.Context, in []byte, name string, args ...string) ([]byte, error) {
	if name == "sync" || name == "mount" {
		m.writes++
		if !strings.Contains(Unwritten(m.root), "ended") {
			m.without = append(m.without, strings.Join(append([]string{name}, args...), " "))
		}
	}
	return m.world.Run(ctx, in, name, args...)
}

func (w *world) synced() bool {
	return slices.ContainsFunc(w.events, func(e string) bool { return strings.HasPrefix(e, "sync") })
}

// The swap failed for another reason, and the disks said that all is well.
func TestNoMarkStaysWhenTheDisksWereGood(t *testing.T) {
	w := newWorld(t)
	w.busy = []string{"0 1"}
	if _, err := Make(t.Context(), w, w.root); err == nil || Unwritten(w.root) != "" {
		t.Errorf("got %v, mark %q", err, Unwritten(w.root))
	}
}

func TestAnOldMarkIsNeverOverwritten(t *testing.T) {
	w := newWorld(t)
	w.put(errorMark, "what the disk said last time")
	_, err := Make(t.Context(), w, w.root)
	if err == nil || !strings.Contains(err.Error(), "what the disk said last time") || w.synced() {
		t.Errorf("got %v after %q", err, w.events)
	}
	if got := Unwritten(w.root); got != "what the disk said last time" {
		t.Errorf("the mark says %q", got)
	}
}

func TestNoWriteWithoutTheMark(t *testing.T) {
	w := newWorld(t)
	w.put("run/other", "")
	if err := os.Symlink("nowhere", w.file("run/kernel-swap")); err != nil { // no mark is there, and none can be made
		t.Fatal(err)
	}
	if _, err := Make(t.Context(), w, w.root); err == nil || w.synced() {
		t.Errorf("got %v after %q", err, w.events)
	}
}

func TestAWriteErrorReplacesTheMark(t *testing.T) {
	w := newWorld(t)
	w.fail = "sync -f /data"
	if _, err := Make(t.Context(), w, w.root); !errors.Is(err, boom) || !strings.Contains(Unwritten(w.root), "boom") {
		t.Errorf("got %v, mark %q", err, Unwritten(w.root))
	}
}
