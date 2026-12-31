package plan

import (
	"errors"
	"os"
	"path/filepath"
	"slices"
	"testing"
)

func TestMarkUsedOnce(t *testing.T) {
	dir := sealed(t)
	r := spy(t, dir, 0)
	if err := MarkUsed(dir); err != nil {
		t.Fatal(err)
	}
	if want := []string{"write used", "sync used", "sync ."}; !slices.Equal(r.steps, want) {
		t.Fatalf("steps: %q", r.steps)
	}
	if err := MarkUsed(dir); !errors.Is(err, ErrUsed) {
		t.Fatalf("second: %v", err)
	}
	if _, err := open(dir); !errors.Is(err, ErrUsed) {
		t.Fatalf("open: %v", err)
	}
}

func TestCrashDuringMarkUsed(t *testing.T) {
	for k := 1; k <= 3; k++ {
		dir := sealed(t)
		if !die(t, dir, k, func() error { return MarkUsed(dir) }) {
			t.Fatalf("step %d: no crash", k)
		}
		if err := MarkUsed(dir); !errors.Is(err, ErrUsed) {
			t.Errorf("step %d: second MarkUsed: %v", k, err)
		}
		if _, err := open(dir); !errors.Is(err, ErrUsed) {
			t.Errorf("step %d: open: %v", k, err)
		}
	}
}

func TestMarkSyncFails(t *testing.T) {
	dir := sealed(t)
	real := disk
	defer func() { disk = real }()
	boom := errors.New("boom")
	disk.sync = func(string) error { return boom }
	if err := MarkUsed(dir); !errors.Is(err, boom) {
		t.Fatalf("got %v", err)
	}
}

func TestMarkDone(t *testing.T) {
	dir := sealed(t)
	if err := MarkDone(dir); err == nil {
		t.Fatal("done before used")
	}
	if err := MarkUsed(dir); err != nil {
		t.Fatal(err)
	}
	r := spy(t, dir, 0)
	if err := MarkDone(dir); err != nil {
		t.Fatal(err)
	}
	if want := []string{"write done", "sync done", "sync ."}; !slices.Equal(r.steps, want) {
		t.Fatalf("steps: %q", r.steps)
	}
	if err := MarkDone(dir); err == nil {
		t.Fatal("done twice")
	}
}

func TestCreate(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "img")
	if err := Create(dir); err != nil {
		t.Fatal(err)
	}
	info, err := os.Stat(dir)
	if err != nil || info.Mode().Perm() != 0o700 {
		t.Fatalf("mode: %v %v", info.Mode(), err)
	}
	if _, err := os.Stat(filepath.Join(dir, ".kernel-swap")); err != nil {
		t.Fatal(err)
	}
	if err := Create(dir); err == nil {
		t.Fatal("created over an old folder")
	}
	// An empty folder is what a crash between mkdir and the marker leaves.
	empty := t.TempDir()
	os.Chmod(empty, 0o755)
	if err := Create(empty); err != nil {
		t.Fatal(err)
	}
	if info, _ := os.Stat(empty); info.Mode().Perm() != 0o700 {
		t.Fatalf("mode: %v", info.Mode())
	}
}

func TestDestroy(t *testing.T) {
	dir := sealed(t)
	if err := MarkUsed(dir); err != nil {
		t.Fatal(err)
	}
	outside := filepath.Join(t.TempDir(), "keep")
	put(t, outside, "not ours")
	os.Symlink(filepath.Dir(outside), filepath.Join(dir, "link"))
	r := spy(t, dir, 0)
	if err := Destroy(dir); err != nil {
		t.Fatal(err)
	}
	if len(r.steps) < 2 || r.steps[0] != "remove plan.json" || r.steps[1] != "sync ." {
		t.Fatalf("plan.json must go first, and stay gone: %q", r.steps)
	}
	if _, err := os.Lstat(dir); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("folder is still there: %v", err)
	}
	if _, err := os.Stat(outside); err != nil {
		t.Fatalf("followed a link: %v", err)
	}
	if err := Destroy(dir); err != nil {
		t.Fatalf("destroy of a folder that is gone: %v", err)
	}
}

func TestDestroyRefuses(t *testing.T) {
	plain := t.TempDir()
	put(t, filepath.Join(plain, "plan.json"), "{}")
	marked := sealed(t)
	link := filepath.Join(t.TempDir(), "link")
	os.Symlink(marked, link)
	// Inside a marked folder, so that only the check of the name can refuse "." and "".
	t.Chdir(marked)
	real := disk
	defer func() { disk = real }()
	disk.remove = func(p string) error { t.Errorf("removed %s", p); return nil }
	for _, dir := range []string{"", ".", "/", "//", "/.", plain, link, filepath.Join(plain, "plan.json")} {
		if err := Destroy(dir); err == nil {
			t.Errorf("Destroy(%q) did not refuse", dir)
		}
	}
}

func TestCrashDuringDestroy(t *testing.T) {
	full := sealed(t)
	r := spy(t, full, 0)
	if err := Destroy(full); err != nil {
		t.Fatal(err)
	}
	steps := slices.Clone(r.steps)
	for k := 1; k <= len(steps); k++ {
		dir := sealed(t)
		if !die(t, dir, k, func() error { return Destroy(dir) }) {
			t.Fatalf("step %d: no crash", k)
		}
		if p, err := open(dir); p != nil || !errors.Is(err, ErrNone) {
			t.Errorf("crash after %q: %v, %v", steps[k-1], p, err)
		}
		// While there is anything left to delete, a second Destroy must be able to finish.
		entries, _ := os.ReadDir(dir)
		if len(entries) > 0 {
			if err := Destroy(dir); err != nil {
				t.Errorf("crash after %q: again: %v", steps[k-1], err)
			}
		}
	}
}
