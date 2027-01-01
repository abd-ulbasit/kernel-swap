package check

import (
	"context"
	"os"
	"strings"
	"testing"
)

// The special files that CRIU can save pass. Every other one is named and refused.
func TestSpecialFiles(t *testing.T) {
	refused := func(kind string) []string {
		return []string{"process 9176 has a " + kind + " open, which cannot be saved", "container postgres"}
	}
	for _, c := range []struct {
		open  string
		words []string
	}{
		{"anon_inode:[eventfd]", nil},
		{"anon_inode:[eventpoll]", nil},
		{"anon_inode:inotify", nil},
		{"anon_inode:[fanotify]", nil},
		{"anon_inode:[signalfd]", nil},
		{"anon_inode:[timerfd]", nil},
		{"anon_inode:[pidfd]", nil},
		{"pidfd:[1234]", nil},
		{"/anon_inode:[userfaultfd]", nil}, // a file with an odd name
		{"anon_inode:[userfaultfd]", refused("[userfaultfd]")},
		{"anon_inode:[perf_event]", refused("[perf_event]")},
		{"anon_inode:bpf-prog", refused("bpf-prog")},
		{"anon_inode:bpf-map", refused("bpf-map")},
		{"anon_inode:[io_uring]", []string{"process 9176 uses io_uring, which cannot be saved"}},
	} {
		t.Run(c.open, func(t *testing.T) {
			w := newWorld(t)
			w.open(t, 9176, "7", c.open)
			w.open(t, 9176, "8", c.open) // twice is no second reason
			wantReason(t, w.judge(t), c.words)
		})
	}
}

func TestPausedContainer(t *testing.T) {
	for text, words := range map[string][]string{
		"1\n": {"it is paused, and the way back would wake it", "container postgres"},
		"0\n": nil,
		"":    nil, // no such file: the kernel has none for the group at the top
	} {
		w := newWorld(t)
		_, c := w.postgres()
		if text != "" {
			w.write(t, "sys/fs/cgroup/"+c.Cgroup+"/cgroup.freeze", text)
		}
		wantReason(t, w.judge(t), words)
	}
}

func TestPodsFailsWhenItCannotSeeWhetherPaused(t *testing.T) {
	for name, harm := range map[string]func(*testing.T, string){
		"unreadable": func(t *testing.T, dir string) {
			// A link to itself cannot be read. A folder would already fail the listing of processes.
			if err := os.Symlink("cgroup.freeze", dir+"/cgroup.freeze"); err != nil {
				t.Fatal(err)
			}
		},
		"no cgroup": func(t *testing.T, dir string) {
			if err := os.RemoveAll(dir); err != nil {
				t.Fatal(err)
			}
		},
	} {
		w := newWorld(t)
		noWait(t, nil)
		_, c := w.postgres()
		harm(t, w.l.Path("/sys/fs/cgroup/"+c.Cgroup))
		if _, err := Pods(context.Background(), w.f, w.l, w.n); err == nil || !strings.Contains(err.Error(), c.ID) {
			t.Errorf("%s: %v", name, err)
		}
	}
}
