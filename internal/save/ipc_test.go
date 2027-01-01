package save

import (
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

const attachedMap = "7f10-7f11 rw-s 00000000 00:01 32768 /SYSV00001c84 (deleted)\n"

// sharing gives pod a a second container c3, with one process each. Those named are attached to the
// memory they share.
func (w *world) sharing(t *testing.T, attached ...string) {
	p := &w.n.Pods[0]
	p.Containers = append(p.Containers, p.Containers[1])
	p.Containers[2].ID = "c3"
	for i, c := range p.Containers {
		p.Containers[i].Name, p.Containers[i].Cgroup = c.ID, "of/"+c.ID
		put(t, w.l.Path("/sys/fs/cgroup/of/"+c.ID+"/memory.current"), "4096\n")
		pid := map[string]string{"s1": "901", "c1": "902", "c3": "903"}[c.ID]
		put(t, w.l.Path("/sys/fs/cgroup/of/"+c.ID+"/cgroup.procs"), pid+"\n")
		put(t, w.l.Path("/proc/"+pid+"/maps"), "7ffc-7ffd rw-p 00000000 00:00 0 [stack]\n")
		if slices.Contains(attached, c.ID) {
			put(t, w.l.Path("/proc/"+pid+"/maps"), attachedMap)
		}
		for _, name := range []string{"ipcns-shm-9.img", "ipcns-sem-9.img", "ipcns-msg-9.img", "ipcns-var-9.img", "core-1.img"} {
			put(t, filepath.Join(w.dir, "images", c.ID, name), "x")
		}
	}
	put(t, filepath.Join(w.dir, "images/c2/ipcns-shm-9.img"), "x")
}

func (w *world) images(t *testing.T, id string) []string {
	entries, err := os.ReadDir(filepath.Join(w.dir, "images", id))
	must(t, err)
	var out []string
	for _, e := range entries {
		out = append(out, e.Name())
	}
	return out
}

// The containers of a pod share System V memory. If two of them bring it back, the second one fails.
// If one that is attached does not, it fails too.
func TestSharedIPCStaysWhereItIsUsed(t *testing.T) {
	for attached, keeper := range map[string]string{"": "c1", "c1": "c1", "c3": "c3"} {
		w := newWorld(t)
		w.sharing(t, attached)
		s := saver{l: w.l, dir: w.dir, n: w.n}
		must(t, s.ipcOnce())
		want := map[string]int{"s1": 5, "c1": 2, "c3": 2, "c2": 1}
		want[keeper] = 5
		for id := range maps.Keys(want) {
			left := w.images(t, id)
			if len(left) != want[id] || SharedIPC(w.dir, id) != (want[id] != 2) {
				t.Errorf("%q is attached: %s has %q", attached, id, left)
			}
			if want[id] == 2 && !slices.Equal(left, []string{"core-1.img", "ipcns-var-9.img"}) {
				t.Errorf("the wrong files are gone: %q", left)
			}
		}
	}
}

// CRIU writes a file only for what is there. A pod with a helper and nothing but a semaphore is such a case.
func TestEachKindOfSharedIPCCounts(t *testing.T) {
	for kind, want := range map[string]bool{"shm": true, "sem": true, "msg": true, "var": false} {
		dir := t.TempDir()
		put(t, filepath.Join(dir, "images/c3/ipcns-"+kind+"-9.img"), "x")
		if SharedIPC(dir, "c3") != want || SharedIPC(dir, "c1") {
			t.Errorf("%s: c3 %v, c1 %v", kind, SharedIPC(dir, "c3"), SharedIPC(dir, "c1"))
		}
	}
}

func TestSharedIPCErrors(t *testing.T) {
	for want, harm := range map[string]func(*world){
		"c1 and c3 are both attached": func(w *world) { w.sharing(t, "c1", "c3") },
		"cgroup": func(w *world) {
			w.sharing(t)
			must(t, os.RemoveAll(w.l.Path("/sys/fs/cgroup/of/c3")))
		},
		// One that stays would only show at the restore, when the old kernel is gone.
		"ipcns-shm-9.img": func(w *world) {
			w.sharing(t)
			file := filepath.Join(w.dir, "images/c3/ipcns-shm-9.img")
			must(t, os.Remove(file))
			must(t, os.MkdirAll(file+"/x", 0o755))
		},
	} {
		w := newWorld(t)
		harm(w)
		s := saver{l: w.l, dir: w.dir, n: w.n}
		if err := s.ipcOnce(); err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("want %q: %v", want, err)
		}
	}
}
