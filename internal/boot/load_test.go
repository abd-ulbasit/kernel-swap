package boot

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/abd-ulbasit/kernel-swap/internal/run"
)

func fakeRoot(t *testing.T, files ...string) string {
	t.Helper()
	root := t.TempDir()
	if err := os.Mkdir(filepath.Join(root, "boot"), 0o755); err != nil {
		t.Fatal(err)
	}
	for _, f := range files {
		if err := os.WriteFile(filepath.Join(root, "boot", f), []byte("x"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return root
}

func TestLoad(t *testing.T) {
	for _, initrd := range []string{"initramfs-7.1.img", "initrd.img-7.1"} {
		root := fakeRoot(t, "vmlinuz-7.1", initrd)
		f := &run.Fake{}
		if err := Load(context.Background(), f, root, "7.1", "ro quiet"); err != nil {
			t.Fatal(err)
		}
		want := "kexec -s -l " + root + "/boot/vmlinuz-7.1 --initrd=" + root + "/boot/" + initrd + " --command-line=ro quiet"
		calls := f.Calls()
		if len(calls) != 1 || calls[0].Line() != want || len(calls[0].Args) != 5 {
			t.Fatalf("calls: %q", calls)
		}
	}
}

// Seen on a machine with 3 GiB: the first try found no free page, the next three worked.
func TestLoadIsTriedAgainWhenMemoryIsFull(t *testing.T) {
	loadPause = 0
	t.Cleanup(func() { loadPause = time.Second })
	root := fakeRoot(t, "vmlinuz-7.1", "initramfs-7.1.img")
	full := errors.New("run kexec: exit code 255 | kexec_file_load failed: Cannot allocate memory")
	for name, c := range map[string]struct {
		err          error
		fails, tries int
		ok           bool
	}{
		"once":          {full, 1, 2, true},
		"three times":   {full, 3, 4, true},
		"always":        {full, 9, 4, false},
		"another error": {errors.New("Operation not permitted"), 1, 1, false},
	} {
		f := &failsFirst{c.fails, c.err, 0}
		if err := Load(t.Context(), f, root, "7.1", "ro"); (err == nil) != c.ok || f.calls != c.tries {
			t.Errorf("%s: %v after %d tries", name, err, f.calls)
		}
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	f := &failsFirst{1, full, 0}
	if err := Load(ctx, f, root, "7.1", "ro"); err == nil || f.calls > 1 {
		t.Errorf("cancelled: %v after %d tries", err, f.calls)
	}
}

// failsFirst fails the first so many calls.
type failsFirst struct {
	fails int
	err   error
	calls int
}

func (f *failsFirst) Run(context.Context, []byte, string, ...string) ([]byte, error) {
	f.calls++
	if f.calls <= f.fails {
		return nil, f.err
	}
	return nil, nil
}

func TestLoadRefuses(t *testing.T) {
	// The files exist, so only the name check can refuse the odd names.
	root := fakeRoot(t, "vmlinuz-7.1", "initramfs-7.1.img", "vmlinuz-only", "initramfs-lonely.img", "vmlinuz-a..b", "initramfs-a..b.img", "vmlinuz-", "initramfs-.img")
	os.Mkdir(filepath.Join(root, "boot", "vmlinuz-dir"), 0o755)
	os.WriteFile(filepath.Join(root, "boot", "initramfs-dir.img"), nil, 0o644)
	os.Mkdir(filepath.Join(root, "boot", "vmlinuz-x"), 0o755)
	os.WriteFile(filepath.Join(root, "boot", "vmlinuz-x", "y"), nil, 0o644)
	os.Mkdir(filepath.Join(root, "boot", "initramfs-x"), 0o755)
	os.WriteFile(filepath.Join(root, "boot", "initramfs-x", "y.img"), nil, 0o644)
	for _, kernel := range []string{"", "8.0", "only", "lonely", "a..b", "x/y", "dir"} {
		f := &run.Fake{}
		err := Load(context.Background(), f, root, kernel, "ro")
		if err == nil || len(f.Calls()) != 0 {
			t.Errorf("kernel %q: err %v, calls %q", kernel, err, f.Calls())
		}
	}
}

func TestLoadError(t *testing.T) {
	boom := errors.New("boom")
	f := &run.Fake{}
	f.FailNth(1, boom)
	if err := Load(context.Background(), f, fakeRoot(t, "vmlinuz-1", "initrd.img-1"), "1", "ro"); !errors.Is(err, boom) {
		t.Fatalf("load: %v", err)
	}
}

// machine is a folder with what internal/quiet looks at, on a machine where all is quiet at once.
func machine(t *testing.T) (root, freeze string) {
	root = t.TempDir()
	freeze = filepath.Join(root, "sys/fs/cgroup/system.slice/cgroup.freeze")
	files := map[string]string{
		"sys/fs/cgroup/system.slice/cgroup.freeze": "0", "sys/fs/cgroup/system.slice/cgroup.events": "frozen 1\n",
		"proc/self/cgroup": "0::/system.slice\n", "proc/self/oom_score_adj": "0", "proc/self/mountinfo": "1 0 8:1 / / rw - ext4 /dev/vda1 rw\n", "sys/block/vda/inflight": "0 0\n"}
	for fd := range 100 { // whichever number an open file gets, it is on the one disk
		files[fmt.Sprintf("proc/self/fdinfo/%d", fd)] = "mnt_id:\t1\n"
	}
	for name, text := range files {
		file := filepath.Join(root, name)
		if err := errors.Join(os.MkdirAll(filepath.Dir(file), 0o755), os.WriteFile(file, []byte(text), 0o644)); err != nil {
			t.Fatal(err)
		}
	}
	return root, freeze
}

// seen notes with every command whether the other programs were frozen.
type seen struct {
	freeze string
	lines  []string
	fail   int
}

var errSeen = errors.New("boom")

func (s *seen) Run(_ context.Context, _ []byte, name string, args ...string) ([]byte, error) {
	data, err := os.ReadFile(s.freeze)
	s.lines = append(s.lines, strings.Join(append([]string{name}, args...), " ")+" "+string(data))
	if len(s.lines) == s.fail {
		err = errSeen
	}
	return nil, err
}

// If Jump comes back, the jump did not happen, and everybody must run again.
func TestJump(t *testing.T) {
	real := jumpNow
	t.Cleanup(func() { jumpNow = real })
	for name, c := range map[string]struct {
		fail   int   // the failing command
		answer error // of the kernel
		want   string
		say    string
	}{
		"the first sync fails":      {1, nil, "sync -f / 0", errSeen.Error()},
		"the second sync fails":     {2, nil, "sync -f / 0|sync -f / 1", errSeen.Error()},
		"the kernel refuses":        {0, errSeen, "sync -f / 0|sync -f / 1|sync 1|jump 1", errSeen.Error()},
		"the kernel does not do it": {0, nil, "sync -f / 0|sync -f / 1|sync 1|jump 1", "still runs"},
	} {
		root, freeze := machine(t)
		s := &seen{freeze: freeze, fail: c.fail}
		jumpNow = func() error {
			data, err := os.ReadFile(freeze)
			s.lines = append(s.lines, "jump "+string(data))
			return errors.Join(err, c.answer)
		}
		err := Jump(t.Context(), s, root)
		if err == nil || errors.Is(err, errSeen) != (c.fail > 0 || c.answer != nil) || strings.Join(s.lines, "|") != c.want || !strings.Contains(err.Error(), c.say) {
			t.Errorf("%s: %v, %q", name, err, s.lines)
		}
		if data, _ := os.ReadFile(freeze); string(data) != "0" {
			t.Errorf("%s: the others stay frozen", name)
		}
	}
}
