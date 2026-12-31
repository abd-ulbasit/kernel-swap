package plan

import (
	"errors"
	"os"
	"path/filepath"
	"slices"
	"testing"
)

// Whatever step of MarkUsed fails, the plan must not be restorable afterwards: not now, and not
// after a power cut that loses the mark.
func TestFailedMarkUsedLeavesNoUsablePlan(t *testing.T) {
	boom := errors.New("no space left on device")
	for step := 1; step <= 3; step++ {
		dir := sealed(t)
		real := disk
		calls := 0
		var removed []string
		fail := func() bool { calls++; return calls == step }
		disk.write = func(p string, d []byte, excl bool) error {
			if fail() {
				return boom // did nothing, like a full disk
			}
			return real.write(p, d, excl)
		}
		disk.sync = func(p string) error {
			if fail() {
				return boom
			}
			return real.sync(p)
		}
		disk.remove = func(p string) error { removed = append(removed, filepath.Base(p)); return real.remove(p) }
		err := MarkUsed(dir)
		disk = real
		if !errors.Is(err, boom) {
			t.Fatalf("step %d: %v", step, err)
		}
		if !slices.Equal(removed, []string{"plan.json"}) {
			t.Errorf("step %d: removed %q", step, removed)
		}
		if p, err := open(dir); p != nil || !errors.Is(err, ErrNone) {
			t.Errorf("step %d: open gave %v, %v", step, p, err)
		}
	}
}

// A second MarkUsed is refused and changes nothing: the plan may be in use.
func TestSecondMarkUsedKeepsThePlan(t *testing.T) {
	dir := sealed(t)
	if err := MarkUsed(dir); err != nil {
		t.Fatal(err)
	}
	if err := MarkUsed(dir); !errors.Is(err, ErrUsed) {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(dir, "plan.json")); err != nil {
		t.Error(err)
	}
}

func TestDiscard(t *testing.T) {
	dir := sealed(t)
	r := spy(t, dir, 0)
	if err := Discard(dir); err != nil {
		t.Fatal(err)
	}
	if want := []string{"remove plan.json", "sync ."}; !slices.Equal(r.steps, want) {
		t.Errorf("steps %q", r.steps)
	}
	if _, err := open(dir); !errors.Is(err, ErrNone) {
		t.Errorf("open: %v", err)
	}
	if _, err := os.Stat(filepath.Join(dir, "pages-1.img")); err != nil {
		t.Error("Discard is quick: it does not delete the images", err)
	}
	for _, again := range []string{dir, filepath.Join(dir, "no-such-folder")} {
		if err := Discard(again); err != nil {
			t.Errorf("%s: %v", again, err)
		}
	}
}

func TestDiscardFails(t *testing.T) {
	for _, step := range []string{"remove", "sync"} {
		dir := sealed(t)
		real := disk
		boom := errors.New("boom")
		if step == "remove" {
			disk.remove = func(string) error { return boom }
		} else {
			disk.sync = func(string) error { return boom }
		}
		err := Discard(dir)
		disk = real
		if !errors.Is(err, boom) {
			t.Errorf("%s: %v", step, err)
		}
	}
}

// The steps above are recorded. This one looks at the real step: it must reach fsync.
func TestSyncPathCallsFsync(t *testing.T) {
	dir := t.TempDir()
	file := filepath.Join(dir, "f")
	put(t, file, "x")
	real := fsync
	defer func() { fsync = real }()
	var got []string
	boom := errors.New("boom")
	fsync = func(f *os.File) error { got = append(got, f.Name()); return boom }
	for _, path := range []string{file, dir} {
		if err := syncPath(path); !errors.Is(err, boom) {
			t.Errorf("%s: %v", path, err)
		}
	}
	if !slices.Equal(got, []string{file, dir}) {
		t.Errorf("synced %q", got)
	}
}

// A new or removed name is only kept when the folder that holds it is synced.
func TestParentFolderIsSynced(t *testing.T) {
	root := t.TempDir()
	dir := filepath.Join(root, "img")
	r := spy(t, root, 0)
	if err := Create(dir); err != nil {
		t.Fatal(err)
	}
	for _, step := range []string{"sync img/.kernel-swap", "sync img", "sync ."} {
		if !slices.Contains(r.steps, step) {
			t.Errorf("Create: no %q in %q", step, r.steps)
		}
	}
	r.steps = nil
	if err := Destroy(dir); err != nil {
		t.Fatal(err)
	}
	if r.steps[len(r.steps)-1] != "sync ." {
		t.Errorf("Destroy does not end with the parent's sync: %q", r.steps)
	}
}
