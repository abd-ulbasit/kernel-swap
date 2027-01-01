package restore

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/abd-ulbasit/kernel-swap/internal/save"
)

// All programs are still asleep when the limits are set, so none can have come to its end.
func TestALimitThatCannotBeSetIsAnError(t *testing.T) {
	const scope = "kubepods.slice/p.slice/c1.scope"
	w := newWorld(t)
	put(t, filepath.Join(w.dir, save.CgroupFile), `{"`+scope+`/init/cpu.weight":"5","kubepods.slice/cpu.weight":"157"}`)
	err := w.restore()
	if err == nil || !strings.Contains(err.Error(), "init/cpu.weight") {
		t.Errorf("one limit is not there, and the error is %v", err)
	}
	if get(w.l.Path("/sys/fs/cgroup/kubepods.slice/cpu.weight")) != "157" {
		t.Error("the others did not get theirs")
	}
}

// As soon as the pod runs, nobody can tell a file it deleted from one that never came back.
func TestEveryFileInMemoryHasToComeBack(t *testing.T) {
	w := newWorld(t)
	w.unpacked = "./PostgreSQL.1\n"
	err := w.restore()
	if err == nil || !strings.Contains(err.Error(), "shm-s1 holds 1 files and folders, and shm.0.tar has 2") || w.at("start") >= 0 {
		t.Errorf("%v: %q", err, w.events)
	}
	w = newWorld(t)
	must(t, os.MkdirAll(w.l.Path(w.p.Node.Shm[0].Target), 0o755))
	put(t, w.l.Path(w.p.Node.Shm[0].Target+"/x"), "")
	w.unpacked = "./x\n"
	if err := w.restore(); err == nil || !strings.Contains(err.Error(), "tmpfs.0.tar") { // it has no such file
		t.Errorf("shared memory is complete: %v", err)
	}
	w = newWorld(t)
	put(t, w.l.Path(w.p.Node.Shm[0].Target+"/x"), "") // more than was saved is as wrong as less
	if err := w.restore(); err == nil || !strings.Contains(err.Error(), "shm-s1 holds 2 files and folders, and shm.0.tar has 1") {
		t.Errorf("one file too many: %v", err)
	}
}
