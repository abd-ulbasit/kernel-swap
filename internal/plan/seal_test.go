package plan

import (
	"context"
	"errors"
	"hash/crc32"
	"net"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"syscall"
	"testing"
)

func TestSealThenOpen(t *testing.T) {
	dir := images(t)
	put(t, filepath.Join(dir, "plan.json.tmp"), "left by a crash")
	p := newPlan()
	if err := Seal(context.Background(), dir, p, func() {}); err != nil {
		t.Fatal(err)
	}
	var names []string
	for name := range p.Files {
		names = append(names, name)
	}
	slices.Sort(names)
	want := []string{".kernel-swap", "c1/core-7.img", "c1/plan.json", "c1/used", "empty.img", "pages-1.img"}
	if !slices.Equal(names, want) {
		t.Fatalf("files: %v", names)
	}
	wantSum := File{Size: 13, CRC: crc32.Checksum([]byte("memory of one"), crc32.MakeTable(crc32.Castagnoli))}
	if p.Files["pages-1.img"] != wantSum {
		t.Fatalf("sum: %+v", p.Files["pages-1.img"])
	}
	got, err := open(dir)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(got, p) || got.Version != 1 {
		t.Fatalf("got %+v\nwant %+v", got, p)
	}
}

// Everything must be on the disk before the rename makes the plan visible.
func TestSealOrder(t *testing.T) {
	dir := images(t)
	r := spy(t, dir, 0)
	if err := Seal(context.Background(), dir, newPlan(), func() {}); err != nil {
		t.Fatal(err)
	}
	at := func(step string) int {
		i := slices.Index(r.steps, step)
		if i < 0 {
			t.Fatalf("no step %q in %q", step, r.steps)
		}
		return i
	}
	write, syncTmp, rename := at("write plan.json.tmp"), at("sync plan.json.tmp"), at("rename plan.json")
	for _, name := range []string{".kernel-swap", "c1/core-7.img", "c1/plan.json", "c1/used", "empty.img", "pages-1.img", "c1", "."} {
		if at("sync "+name) > write {
			t.Errorf("%s synced after the plan was written: %q", name, r.steps)
		}
	}
	if !(write < syncTmp && syncTmp < rename) {
		t.Errorf("order: %q", r.steps)
	}
	if rename != len(r.steps)-2 || r.steps[len(r.steps)-1] != "sync ." {
		t.Errorf("after the rename only the folder sync: %q", r.steps)
	}
}

func TestSealRefuses(t *testing.T) {
	cases := map[string]func(t *testing.T, dir string){
		"symlink": func(t *testing.T, dir string) { os.Symlink("pages-1.img", filepath.Join(dir, "c1", "link")) },
		"pipe": func(t *testing.T, dir string) {
			if err := syscall.Mkfifo(filepath.Join(dir, "c1", "link"), 0o600); err != nil {
				t.Fatal(err)
			}
		},
		"symlink as tmp": func(t *testing.T, dir string) { os.Symlink("pages-1.img", filepath.Join(dir, "plan.json.tmp")) },
	}
	for name, spoil := range cases {
		dir := images(t)
		spoil(t, dir)
		err := Seal(context.Background(), dir, newPlan(), func() {})
		if err == nil || !(strings.Contains(err.Error(), "link") || strings.Contains(err.Error(), "plan.json.tmp")) ||
			!strings.Contains(err.Error(), "not a regular file") {
			t.Errorf("%s: %v", name, err)
		}
		if _, err := open(dir); !errors.Is(err, ErrNone) {
			t.Errorf("%s: open: %v", name, err)
		}
	}
}

func TestSealRefusesSocket(t *testing.T) {
	// A socket path has a short length limit, so this folder is made by hand.
	dir, err := os.MkdirTemp("", "s")
	if err != nil {
		t.Fatal(err)
	}
	defer os.RemoveAll(dir)
	if err := Create(dir); err != nil {
		t.Fatal(err)
	}
	l, err := net.Listen("unix", filepath.Join(dir, "sock"))
	if err != nil {
		t.Fatal(err)
	}
	defer l.Close()
	if err := Seal(context.Background(), dir, newPlan(), func() {}); err == nil || !strings.Contains(err.Error(), "sock is not a regular file") {
		t.Fatalf("got %v", err)
	}
}

func TestSealRefusesBadIDAndSecondSeal(t *testing.T) {
	p := newPlan()
	p.ID = "abc"
	if err := Seal(context.Background(), images(t), p, func() {}); err == nil {
		t.Error("bad ID accepted")
	}
	dir := sealed(t)
	if err := Seal(context.Background(), dir, newPlan(), func() {}); err == nil {
		t.Error("sealed twice")
	}
	for _, mark := range []string{"used", "done"} {
		dir := images(t)
		put(t, filepath.Join(dir, mark), "")
		if err := Seal(context.Background(), dir, newPlan(), func() {}); err == nil {
			t.Errorf("sealed a folder marked %s", mark)
		}
	}
}

// Rename is the point where the plan starts to exist. A crash before it leaves no plan.
// A crash right after it leaves a complete one, because everything was synced before.
func TestCrashDuringSeal(t *testing.T) {
	full := images(t)
	r := spy(t, full, 0)
	if err := Seal(context.Background(), full, newPlan(), func() {}); err != nil {
		t.Fatal(err)
	}
	steps := slices.Clone(r.steps)
	renamed := slices.Index(steps, "rename plan.json") + 1
	for k := 1; k <= len(steps); k++ {
		dir := images(t)
		if !die(t, dir, k, func() error { return Seal(context.Background(), dir, newPlan(), func() {}) }) {
			t.Fatalf("step %d: no crash", k)
		}
		p, err := open(dir)
		if k < renamed && (p != nil || !errors.Is(err, ErrNone)) {
			t.Errorf("crash after %q: %v, %v", steps[k-1], p, err)
		}
		if k >= renamed && (err != nil || len(p.Files) != 6) {
			t.Errorf("crash after %q: %v", steps[k-1], err)
		}
	}
}

// A step that fails, and does not crash, must leave no plan behind.
func TestSealStepFails(t *testing.T) {
	boom := errors.New("boom")
	full := images(t)
	real := disk
	r := spy(t, full, 0)
	if err := Seal(context.Background(), full, newPlan(), func() {}); err != nil {
		t.Fatal(err)
	}
	disk = real
	for k := 1; k <= len(r.steps); k++ {
		dir := images(t)
		n := 0
		// The failing step does nothing, like a full or broken disk.
		step := func(do func() error) error {
			if n++; n == k {
				return boom
			}
			return do()
		}
		disk = ops{
			write:  func(p string, d []byte, x bool) error { return step(func() error { return real.write(p, d, x) }) },
			sync:   func(p string) error { return step(func() error { return real.sync(p) }) },
			rename: func(a, b string) error { return step(func() error { return real.rename(a, b) }) },
			remove: real.remove,
		}
		err := Seal(context.Background(), dir, newPlan(), func() {})
		disk = real
		if !errors.Is(err, boom) {
			t.Fatalf("step %d: %v", k, err)
		}
		if _, err := open(dir); !errors.Is(err, ErrNone) {
			t.Errorf("step %d failed, open says %v", k, err)
		}
	}
}

// A folder without the marker could be sealed but never destroyed.
func TestSealNeedsMarker(t *testing.T) {
	for name, spoil := range map[string]func(marker string){
		"missing": func(marker string) { os.Remove(marker) },
		"folder": func(marker string) {
			os.Remove(marker)
			os.Mkdir(marker, 0o700)
		},
	} {
		dir := images(t)
		spoil(filepath.Join(dir, ".kernel-swap"))
		if err := Seal(context.Background(), dir, newPlan(), func() {}); err == nil || !strings.Contains(err.Error(), ".kernel-swap") {
			t.Errorf("%s marker: %v", name, err)
		}
		if _, err := open(dir); !errors.Is(err, ErrNone) {
			t.Errorf("%s marker: open: %v", name, err)
		}
	}
}

func TestNewID(t *testing.T) {
	a, b := NewID(), NewID()
	if a == b || !validID(a) || !validID(b) {
		t.Fatalf("%q %q", a, b)
	}
}
