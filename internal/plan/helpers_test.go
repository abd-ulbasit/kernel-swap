package plan

import (
	"context"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/abd-ulbasit/kernel-swap/internal/facts"
	"github.com/abd-ulbasit/kernel-swap/internal/node"
)

const (
	testID  = "0123456789abcdef0123456789abcdef"
	cmdline = "ro kernelswap.id=" + testID + " panic=10"
	kernel  = "7.3.11-new"
)

func newPlan() *Plan {
	return &Plan{
		ID: testID, From: "7.2-old", To: kernel,
		Created: time.Date(2026, 12, 31, 10, 0, 0, 0, time.UTC),
		Node: node.Node{
			Pods: []node.Pod{{Namespace: "default", Name: "db-0", UID: "u1", Containers: []node.Container{{ID: "c1", Kind: "sandbox", Pid: 42}}}},
			Shm:  []node.Mount{{Source: "shm", Target: "/run/shm", Type: "tmpfs"}},
		},
		Facts: facts.Facts{"pod/default/db-0/restarts": "0"},
	}
}

func put(t testing.TB, path, data string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(data), 0o600); err != nil {
		t.Fatal(err)
	}
}

// images makes a marked folder with a few image files in it.
func images(t testing.TB) string {
	t.Helper()
	dir := filepath.Join(t.TempDir(), "img")
	if err := Create(dir); err != nil {
		t.Fatal(err)
	}
	put(t, filepath.Join(dir, "pages-1.img"), "memory of one")
	put(t, filepath.Join(dir, "c1", "core-7.img"), "registers")
	put(t, filepath.Join(dir, "c1", "used"), "a file deeper down, not a mark")
	put(t, filepath.Join(dir, "c1", "plan.json"), "a file deeper down, not the plan")
	put(t, filepath.Join(dir, "empty.img"), "")
	return dir
}

func sealed(t testing.TB) string {
	t.Helper()
	dir := images(t)
	if err := Seal(context.Background(), dir, newPlan(), func() {}); err != nil {
		t.Fatal(err)
	}
	return dir
}

func open(dir string) (*Plan, error) { return Open(dir, cmdline, kernel) }

// record replaces the disk steps with ones that note what was done. With stopAt above zero the
// "machine" dies right after that step: it panics, so nothing after it runs.
type record struct {
	steps  []string
	stopAt int
	after  func(n int) // called after each step, counted from 0
}

type crash struct{}

func spy(t *testing.T, root string, stopAt int) *record {
	t.Helper()
	real := disk
	t.Cleanup(func() { disk = real })
	r := &record{stopAt: stopAt}
	step := func(op, path string, err error) error {
		rel, _ := filepath.Rel(root, path)
		r.steps = append(r.steps, op+" "+filepath.ToSlash(rel))
		if r.after != nil {
			r.after(len(r.steps) - 1)
		}
		if len(r.steps) == r.stopAt {
			panic(crash{})
		}
		return err
	}
	disk = ops{
		write:  func(p string, d []byte, excl bool) error { return step("write", p, real.write(p, d, excl)) },
		sync:   func(p string) error { return step("sync", p, real.sync(p)) },
		rename: func(a, b string) error { return step("rename", b, real.rename(a, b)) },
		remove: func(p string) error { return step("remove", p, real.remove(p)) },
	}
	return r
}

// die runs f and reports whether the simulated crash stopped it. The real disk steps are back afterwards.
func die(t *testing.T, root string, stopAt int, f func() error) (crashed bool) {
	t.Helper()
	real := disk
	defer func() {
		disk = real
		if v := recover(); v != nil {
			if _, ok := v.(crash); !ok {
				panic(v)
			}
			crashed = true
		}
	}()
	spy(t, root, stopAt)
	if err := f(); err != nil {
		t.Fatal(err)
	}
	return false
}
