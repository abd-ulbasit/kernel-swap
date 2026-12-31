package boot

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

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

func TestLoadAndJumpErrors(t *testing.T) {
	boom := errors.New("boom")
	f := &run.Fake{}
	f.FailNth(1, boom)
	if err := Load(context.Background(), f, fakeRoot(t, "vmlinuz-1", "initrd.img-1"), "1", "ro"); !errors.Is(err, boom) {
		t.Fatalf("load: %v", err)
	}
	for n, want := range map[int]string{1: "sync", 2: "sync|kexec -e"} {
		f = &run.Fake{}
		f.FailNth(n, boom)
		err := Jump(context.Background(), f)
		var lines []string
		for _, c := range f.Calls() {
			lines = append(lines, c.Line())
		}
		if !errors.Is(err, boom) || strings.Join(lines, "|") != want {
			t.Fatalf("jump failing call %d: %v, %q", n, err, lines)
		}
	}
}

func TestJump(t *testing.T) {
	f := &run.Fake{}
	if err := Jump(context.Background(), f); err != nil {
		t.Fatal(err)
	}
	calls := f.Calls()
	if len(calls) != 2 || calls[0].Line() != "sync" || calls[1].Line() != "kexec -e" {
		t.Fatalf("calls: %q", calls)
	}
}
