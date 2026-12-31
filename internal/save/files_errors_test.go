package save

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

const slice = "/sys/fs/cgroup/kubepods.slice"

// A setting that is left out is not written back after the jump.
func TestCPUSetsAreSaved(t *testing.T) {
	w := newWorld(t)
	put(t, w.l.Path(slice+"/cpuset.cpus"), "0-3\n")
	put(t, w.l.Path(slice+"/cpuset.mems"), "0\n")
	must(t, w.save(Options{}))
	var got map[string]string
	must(t, json.Unmarshal([]byte(get(t, filepath.Join(w.dir, CgroupFile))), &got))
	if got["kubepods.slice/cpuset.cpus"] != "0-3" || got["kubepods.slice/cpuset.mems"] != "0" {
		t.Errorf("%v", got)
	}
}

func TestSaveNeedsEveryCgroupSetting(t *testing.T) {
	for name, spoil := range map[string]func(*world){
		"one cannot be read": func(w *world) { must(t, os.Symlink("nowhere", w.l.Path(slice+"/cpu.max"))) },
		"there are none": func(w *world) {
			must(t, os.RemoveAll(w.l.Path(slice)))
			must(t, os.MkdirAll(w.l.Path(slice), 0o755))
		},
	} {
		w := newWorld(t)
		spoil(w)
		if err := w.save(Options{}); err == nil {
			t.Errorf("%s: no error", name)
		}
	}
}

// Without a complete copy there is no way back, so the original must stay as it is.
func TestStateStaysWhenItsCopyCannotBeWritten(t *testing.T) {
	w := newWorld(t)
	must(t, os.MkdirAll(filepath.Join(w.dir, "state", "c1.json.new"), 0o700))
	was := get(t, w.statePath("c1"))
	s := saver{l: w.l, dir: w.dir}
	err := s.fixState(target{"default/a", w.n.Pods[0].Containers[1]})
	if err == nil || get(t, w.statePath("c1")) != was {
		t.Errorf("%v, changed: %v", err, get(t, w.statePath("c1")) != was)
	}
}

// A new file takes the place of the old one. Writing into the old one could be cut half way.
func TestReplaceDoesNotWriteIntoTheOldFile(t *testing.T) {
	dir := t.TempDir()
	file, old := filepath.Join(dir, "f"), filepath.Join(dir, "old")
	put(t, file, "before")
	must(t, os.Link(file, old))
	must(t, Replace(file, []byte("after")))
	if get(t, file) != "after" || get(t, old) != "before" {
		t.Errorf("new %q, old %q", get(t, file), get(t, old))
	}
}

// The kernel follows 40 links and no more.
func TestResolveDestFollowsAsManyLinksAsTheKernel(t *testing.T) {
	rootfs := t.TempDir()
	for i := range maxLinks + 1 {
		must(t, os.Symlink("l"+strconv.Itoa(i+1), filepath.Join(rootfs, "l"+strconv.Itoa(i))))
	}
	// From l1 there are 40 links to the end, from l0 one more.
	if got, err := ResolveDest(rootfs, "/l1"); err != nil || got != "/l41" {
		t.Errorf("40 links: %q %v", got, err)
	}
	if _, err := ResolveDest(rootfs, "/l0"); err == nil || !strings.Contains(err.Error(), "too many") {
		t.Errorf("41 links: %v", err)
	}
}
