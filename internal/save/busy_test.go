package save

import (
	"context"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/abd-ulbasit/kernel-swap/internal/node"
	"github.com/abd-ulbasit/kernel-swap/internal/run"
)

func process(words ...string) string { return strings.Join(words, "\x00") + "\x00" }

// kernel-swap was killed with -9 while CRIU saves c1. CRIU has thawed it for that time, so runc says
// that it runs, and at the end CRIU freezes it again.
func TestResumeWaitsForASaveThatStillRuns(t *testing.T) {
	for name, words := range map[string][]string{
		"runc": {"/var/lib/rancher/k3s/data/current/bin/runc", "--root", "x", "checkpoint", "--leave-running", "c1"},
		"criu": {"criu", "swrk", "3"},
	} {
		w := newWorld(t)
		put(t, w.l.Path("/proc/7/cmdline"), process(words...))
		put(t, w.l.Path("/proc/8/cmdline"), process("runc", "--root", "x", "init")) // not a save
		put(t, w.l.Path("/proc/9/cmdline"), "")                                     // a process of the kernel
		w.paused["s1"] = true
		ended := make(chan struct{})
		time.AfterFunc(200*time.Millisecond, func() {
			defer close(ended)
			w.mu.Lock()
			w.paused["c1"] = true
			w.mu.Unlock()
			os.RemoveAll(w.l.Path("/proc/7"))
		})
		must(t, Resume(context.Background(), w, w.l, w.dir))
		<-ended
		if len(w.paused) != 0 {
			t.Errorf("%s: frozen for ever: %v", name, w.paused)
		}
	}
}

// A CRIU that hangs must not hold up the other pods for ever, and nobody may say that all is well.
func TestResumeTellsOfASaveThatNeverEnds(t *testing.T) {
	old := saversLimit
	saversLimit = 100 * time.Millisecond
	defer func() { saversLimit = old }()
	w := newWorld(t)
	put(t, w.l.Path("/proc/7/cmdline"), process("criu", "swrk", "3"))
	w.paused["s1"] = true
	err := Resume(context.Background(), w, w.l, w.dir)
	if err == nil || !strings.Contains(err.Error(), "criu swrk 3") || len(w.paused) != 0 {
		t.Errorf("%v, paused %v", err, w.paused)
	}
}

// deafRunc says that it woke a container, and did not.
type deafRunc struct{ *world }

func (d deafRunc) Run(ctx context.Context, stdin []byte, name string, args ...string) ([]byte, error) {
	if args[len(args)-1] == "c1" {
		return nil, nil
	}
	return d.world.Run(ctx, stdin, name, args...)
}

func TestResumeLooksWhetherAllAreAwake(t *testing.T) {
	w := newWorld(t)
	w.paused["c1"] = true
	if err := Resume(context.Background(), deafRunc{w}, w.l, w.dir); err == nil || !strings.Contains(err.Error(), "still paused: c1") {
		t.Errorf("got %v", err)
	}
}

// The usual limit of a command is ten minutes. At 20 MB/s that is 12 GB, and then CRIU would be killed
// in the middle, with the pod's connections in its hands.
func TestTheLimitOfASaveGrowsWithTheMemory(t *testing.T) {
	w := newWorld(t)
	s := saver{ctx: t.Context(), l: w.l}
	c := w.n.Pods[0].Containers[1]
	for bytes, want := range map[string]time.Duration{"4096\n": 10 * time.Minute, "40000000000\n": 10*time.Minute + 8000*time.Second} {
		put(t, w.l.Path("/sys/fs/cgroup/"+c.Cgroup+"/memory.current"), bytes)
		if got, err := s.timeFor(c); err != nil || got != want {
			t.Errorf("%q: %v %v", bytes, got, err)
		}
	}
	put(t, w.l.Path("/sys/fs/cgroup/"+c.Cgroup+"/memory.current"), "max\n")
	if _, err := s.timeFor(c); err == nil {
		t.Error("no error for a size that is no number")
	}
	// It reaches the command: runc needs a second here, and everything else may take a millisecond.
	put(t, w.l.Path("/sys/fs/cgroup/"+c.Cgroup+"/memory.current"), "4096\n")
	put(t, w.l.Bin()+"/runc", "#!/bin/sh\nsleep 1\necho done > "+w.l.Path("/done")+"\n")
	must(t, os.Chmod(w.l.Bin()+"/runc", 0o755))
	s = saver{ctx: t.Context(), l: node.Layout{Root: w.l.Root}, r: run.Real{Limit: time.Millisecond}, dir: t.TempDir()}
	if err := s.checkpoint(target{"default/a", c}); err != nil || get(t, w.l.Path("/done")) != "done\n" {
		t.Errorf("killed in the middle: %v", err)
	}
}
