package quiet

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"
)

var boom = errors.New("boom")

// The first shows a disk read-only that others write to. A remount through it makes all of them read-only.
const mounts = `6 1 0:1 /root/usr /usr ro,relatime - btrfs /dev/vda2 rw,discard=async,subvol=/root
7 1 0:4 / /archive ro,relatime - btrfs /dev/vdd ro,discard=async
1 0 0:1 /root / rw,relatime - btrfs /dev/vda2 rw,seclabel,discard=async,subvol=/root
2 1 0:1 /home /home rw,noatime - btrfs /dev/vda2 rw,discard=async,subvol=/home
3 1 0:2 / /data rw,nosuid,relatime - btrfs /dev/vdb rw,discard=async
4 1 0:3 / /quiet rw - btrfs /dev/vdc rw,space_cache=v2
5 1 8:1 / /boot rw - ext4 /dev/vda1 rw,discard
8 1 0:9 / /run rw - tmpfs tmpfs rw
9 1 0:10 / /remote rw - fuse.sshfs /dev/fuse rw
`

// world is a small kernel in a folder. It moves on whenever somebody waits: groups freeze and
// disks answer a while after they were asked.
type world struct {
	t      *testing.T
	mu     sync.Mutex // a write that somebody gave up goes on beside the way back
	root   string
	events []string
	fail   string
	busy   []string // what the disk says at each wait, the last one stays
	slow   string   // a group that never freezes
	cancel context.CancelFunc
	waits  int
}

func (w *world) file(name string) string { return filepath.Join(w.root, name) }

func (w *world) put(name, text string) {
	w.t.Helper()
	if err := errors.Join(os.MkdirAll(filepath.Dir(w.file(name)), 0o755), os.WriteFile(w.file(name), []byte(text), 0o644)); err != nil {
		w.t.Fatal(err)
	}
}

func (w *world) get(name string) string {
	data, err := os.ReadFile(w.file(name))
	if err != nil {
		return err.Error()
	}
	return strings.TrimSpace(string(data))
}

func init() { freezeLimit = limit } // every step of the pretend kernel writes files

func newWorld(t *testing.T) *world {
	w := &world{t: t, root: t.TempDir(), busy: []string{"0 3", "0 0"}}
	for group, frozen := range map[string]string{"system.slice": "0", "user.slice": "0", "init.scope": "0", "machine.slice": "1"} {
		w.put("sys/fs/cgroup/"+group+"/cgroup.freeze", frozen)
		w.put("sys/fs/cgroup/"+group+"/cgroup.events", "populated 1\nfrozen "+frozen+"\n")
	}
	w.put("sys/fs/cgroup/user.slice/a.scope/cgroup.procs", "")
	w.put("sys/fs/cgroup/kernel-swap/cgroup.freeze", "0") // left by a run that was killed
	w.put("sys/fs/cgroup/kernel-swap/cgroup.events", "populated 0\nfrozen 0\n")
	for _, folder := range []string{"data", "quiet", "boot"} {
		w.put(folder+"/file", "")
	}
	w.put("proc/self/cgroup", "0::/user.slice/a.scope\n")
	w.put("proc/self/oom_score_adj", "0")
	w.put("proc/self/mountinfo", mounts)
	w.put("sys/block/vda/inflight", "       0       47\n")
	w.put("sys/block/loop0/inflight", "       0        0\n")
	oldWait, oldDevice := wait, deviceAt
	wait, deviceAt = w.step, w.deviceAt
	t.Cleanup(func() { wait, deviceAt = oldWait, oldDevice })
	return w
}

// deviceAt: the last one that was mounted at a folder is the one that is seen there.
func (w *world) deviceAt(_, folder string) (string, error) {
	if _, err := os.Stat(w.file(folder)); err != nil {
		return "", err
	}
	device := ""
	for line := range strings.Lines(w.get("proc/self/mountinfo")) {
		if f := strings.Fields(line); f[4] == folder {
			device = f[2]
		}
	}
	return device, nil
}

func (w *world) step(time.Duration) {
	w.waits++
	// A frozen process cannot wake anybody, least of all itself.
	if w.get("sys/fs/cgroup/user.slice/cgroup.freeze") == "1" && w.get("sys/fs/cgroup/kernel-swap/cgroup.procs") != strconv.Itoa(os.Getpid()) || w.get("sys/fs/cgroup/kernel-swap/cgroup.freeze") == "1" {
		w.t.Fatal("the tool froze itself")
	}
	files, _ := filepath.Glob(w.file("sys/fs/cgroup/*/cgroup.freeze"))
	for _, file := range files {
		group := filepath.Base(filepath.Dir(file))
		if group != w.slow {
			w.put("sys/fs/cgroup/"+group+"/cgroup.events", "populated 1\nfrozen "+w.get("sys/fs/cgroup/"+group+"/cgroup.freeze")+"\n")
		}
	}
	// Only a disk that nobody writes to gets quiet.
	if _, err := os.Stat(w.file("sys/block")); err == nil && w.allFrozen() {
		w.put("sys/block/vda/inflight", w.busy[0])
		w.busy = w.busy[min(1, len(w.busy)-1):]
	}
	if w.cancel != nil {
		w.cancel()
	}
}

func (w *world) allFrozen() bool {
	files, _ := filepath.Glob(w.file("sys/fs/cgroup/*.s*/cgroup.events"))
	return !slices.ContainsFunc(files, func(f string) bool {
		data, _ := os.ReadFile(f)
		wanted, _ := os.ReadFile(filepath.Join(filepath.Dir(f), "cgroup.freeze"))
		return string(wanted) != "1" || !strings.Contains(string(data), "frozen 1")
	})
}

func (w *world) Run(ctx context.Context, _ []byte, name string, args ...string) ([]byte, error) {
	w.mu.Lock()
	defer w.mu.Unlock()
	line := strings.Join(append([]string{name}, args...), " ")
	if err := ctx.Err(); err != nil {
		return nil, fmt.Errorf("%s: %w", line, err)
	}
	if name == "sync" && w.get("sys/fs/cgroup/kernel-swap/cgroup.procs") != strconv.Itoa(os.Getpid()) {
		w.t.Errorf("%s runs in a group that will be frozen, and then it would never end", line)
	}
	if w.allFrozen() {
		line += " (all frozen)"
	}
	w.events = append(w.events, line)
	if w.fail != "" && strings.HasPrefix(line, w.fail) {
		return nil, boom
	}
	return nil, nil
}

func TestMake(t *testing.T) {
	w := newWorld(t)
	back, err := Make(t.Context(), w, w.root)
	if err != nil {
		t.Fatal(err)
	}
	want := []string{"sync -f /", "sync -f /data", "sync -f /quiet", "sync -f /boot",
		"mount -o remount,rw,relatime,nodiscard -- /dev/vda2 /",
		"mount -o remount,rw,nosuid,relatime,nodiscard -- /dev/vdb /data",
		"sync -f / (all frozen)", "sync -f /data (all frozen)", "sync -f /quiet (all frozen)", "sync -f /boot (all frozen)",
		"sync (all frozen)"}
	if !slices.Equal(w.events, want) {
		t.Errorf("got  %q\nwant %q", w.events, want)
	}
	if got := w.get("sys/fs/cgroup/kernel-swap/cgroup.procs"); got != strconv.Itoa(os.Getpid()) {
		t.Errorf("own group holds %q", got)
	}
	if got := w.get("proc/self/oom_score_adj"); got != "-1000" {
		t.Errorf("oom_score_adj %q", got)
	}
	if !w.allFrozen() || w.get("sys/block/vda/inflight") != "0 0" {
		t.Error("not quiet")
	}
	w.events = nil
	// The real kernel removes these files together with the group.
	for _, name := range []string{"procs", "freeze", "events"} {
		os.Remove(w.file("sys/fs/cgroup/kernel-swap/cgroup." + name))
	}
	if err := back(); err != nil || w.entered() {
		t.Fatalf("%v, own group still there: %v", err, w.entered())
	}
	w.asBefore("after back")
	want = []string{"mount -o remount,rw,nosuid,relatime,discard=async -- /dev/vdb /data", "mount -o remount,rw,relatime,discard=async -- /dev/vda2 /"}
	if !slices.Equal(w.events, want) {
		t.Errorf("got  %q\nwant %q", w.events, want)
	}
}

func (w *world) asBefore(when string) {
	w.t.Helper()
	for group, want := range map[string]string{"system.slice": "0", "user.slice": "0", "init.scope": "0", "machine.slice": "1"} {
		if got := w.get("sys/fs/cgroup/" + group + "/cgroup.freeze"); got != want {
			w.t.Errorf("%s: %s: freeze %q, want %q", when, group, got, want)
		}
	}
	pid := strconv.Itoa(os.Getpid())
	if w.get("sys/fs/cgroup/kernel-swap/cgroup.procs") == pid && w.get("sys/fs/cgroup/user.slice/a.scope/cgroup.procs") != pid {
		w.t.Errorf("%s: not back in the old group", when)
	}
}

func (w *world) entered() bool {
	_, err := os.Stat(w.file("sys/fs/cgroup/kernel-swap"))
	return err == nil
}

// One quiet look is luck: the next request may be on its way.
func TestDrainWantsFiveInARow(t *testing.T) {
	w := newWorld(t)
	w.busy = []string{"0 0", "0 0", "0 0", "1 0", "0 0", "0 0", "0 0", "0 0", "0 1", "0 0"}
	if _, err := Make(t.Context(), w, w.root); err != nil || len(w.busy) != 1 || w.waits < 14 {
		t.Errorf("%v after %d waits, left %q", err, w.waits, w.busy)
	}
}

func TestFailuresAreTakenBack(t *testing.T) {
	for name, c := range map[string]struct {
		plant func(*world)
		want  string
	}{
		"a write before": {func(w *world) { w.fail = "sync -f /data" }, "write everything on /data to the disk"},
		"a write after":  {func(w *world) { w.fail = "sync -f /quiet (all" }, "write everything on /quiet to the disk"},
		"the last sync":  {func(w *world) { w.fail = "sync (all" }, "boom"},
		"remount":        {func(w *world) { w.fail = "mount -o remount,rw,nosuid" }, "boom"},
		"never frozen":   {func(w *world) { w.slow = "system.slice" }, "system.slice still runs"},
		"never quiet":    {func(w *world) { w.busy = []string{"0 1"} }, `disk vda is busy: "0 1"`},
		"only reads":     {func(w *world) { w.busy = []string{"2 0"} }, `disk vda is busy: "2 0"`},
		"unknown format": {func(w *world) { w.busy = []string{"0"} }, "disk vda is busy"},
		"no disk":        {func(w *world) { os.RemoveAll(w.file("sys/block")) }, "no disk"},
		"cgroup v1":      {func(w *world) { w.put("proc/self/cgroup", "1:cpu:/\n0::/a\n") }, "own cgroup"},
		"two lines":      {func(w *world) { w.put("proc/self/cgroup", "0::/a\n0::/b\n") }, "own cgroup"},
		"a way out":      {func(w *world) { w.put("proc/self/cgroup", "0::/../../etc\n") }, "own cgroup"},
		"no mounts":      {func(w *world) { os.Remove(w.file("proc/self/mountinfo")) }, "mountinfo"},
		"no process": {func(w *world) {
			os.Remove(w.file("proc/self/oom_score_adj"))
			os.Mkdir(w.file("proc/self/oom_score_adj"), 0o755)
		}, "oom_score_adj"},
		"a group without it": {func(w *world) { os.Remove(w.file("sys/fs/cgroup/init.scope/cgroup.events")) }, "init.scope"},
		"nothing to freeze": {func(w *world) {
			for _, g := range []string{"system.slice", "user.slice", "init.scope"} {
				w.put("sys/fs/cgroup/"+g+"/cgroup.freeze", "1")
			}
		}, "no cgroup to freeze"},
	} {
		t.Run(name, func(t *testing.T) {
			w := newWorld(t)
			c.plant(w)
			before := w.get("sys/fs/cgroup/system.slice/cgroup.freeze")
			back, err := Make(t.Context(), w, w.root)
			if back != nil || err == nil || !strings.Contains(err.Error(), c.want) {
				t.Fatalf("got %v, want %q", err, c.want)
			}
			if before == "0" {
				w.asBefore(name)
			}
			if n := strings.Count(strings.Join(w.events, "\n"), "nodiscard"); n != strings.Count(strings.Join(w.events, "\n"), "discard=async") {
				t.Errorf("discards are not on again: %q", w.events)
			}
		})
	}
}

// Everything is frozen when the cancel comes. The way back must still work.
func TestCancelWhileFrozen(t *testing.T) {
	w := newWorld(t)
	w.busy = []string{"0 1"}
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	w.cancel = func() {
		if w.allFrozen() {
			cancel()
		}
	}
	if _, err := Make(ctx, w, w.root); !errors.Is(err, context.Canceled) {
		t.Fatalf("got %v", err)
	}
	w.asBefore("cancel")
	if last := w.events[len(w.events)-1]; !strings.Contains(last, "discard=async -- /dev/vda2") {
		t.Errorf("last command %q", last)
	}
}

// It must not hold everybody for the whole limit after the user gave up.
func TestCancelWhileTheDiskIsBusy(t *testing.T) {
	w := newWorld(t)
	w.busy = []string{"0 1"}
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	at := 0
	w.cancel = func() {
		if at == 0 && strings.HasPrefix(w.events[len(w.events)-1], "sync (all") {
			at = w.waits
			cancel()
		}
	}
	if _, err := Make(ctx, w, w.root); !errors.Is(err, context.Canceled) || at == 0 || w.waits > at+1 {
		t.Fatalf("got %v, cancelled at %d, %d waits", err, at, w.waits)
	}
	w.asBefore("cancel")
}

func TestPanicIsTakenBack(t *testing.T) {
	w := newWorld(t)
	w.cancel = func() {
		if w.allFrozen() {
			panic("boom")
		}
	}
	defer func() {
		if recover() == nil {
			t.Error("the panic is hidden")
		}
		w.asBefore("panic")
	}()
	Make(t.Context(), w, w.root)
}

func FuzzOwnGroup(f *testing.F) {
	f.Add("0::/user.slice\n")
	f.Add("0::/../x")
	f.Fuzz(func(t *testing.T, text string) {
		root := t.TempDir()
		m := &maker{ctx: t.Context(), root: filepath.Join(root, "machine")}
		for _, dir := range []string{"proc/self", "sys/fs/cgroup"} {
			if err := os.MkdirAll(m.path(dir), 0o755); err != nil {
				t.Fatal(err)
			}
		}
		if err := os.WriteFile(m.path("proc/self/cgroup"), []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
		_ = m.leaveGroup()
		_ = m.back()
		if entries, err := os.ReadDir(root); err != nil || len(entries) != 1 {
			t.Fatalf("wrote outside of the machine: %v %v", entries, err)
		}
	})
}
