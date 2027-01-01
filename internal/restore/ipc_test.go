package restore

import (
	"path/filepath"
	"testing"

	"github.com/abd-ulbasit/kernel-swap/internal/node"
)

// CRIU writes no ipcns-shm image if there is no shared memory (lazy images). A pod whose only shared
// thing is a semaphore or a message queue has only ipcns-sem or ipcns-msg in the keeper's images.
func TestTheOneWithTheSharedPartStartsFirst(t *testing.T) {
	for _, kind := range []string{"shm", "sem", "msg"} {
		w := newWorld(t)
		p := &w.p.Node.Pods[1]
		p.Containers = append(p.Containers, node.Container{ID: "c3", Kind: "container", Pid: 202,
			Bundle: filepath.Join(w.l.Tasks(), "c3"), Stdout: w.l.Path("/io/c3-out"), Stderr: w.l.Path("/io/c3-err")})
		w.pids["c3"] = 600
		put(t, filepath.Join(w.dir, "images", "c3", "ipcns-"+kind+"-9.img"), "")
		x := restorer{r: w, l: w.l, n: w.p.Node, dir: w.dir}
		first, others := x.byTurn()
		if len(first) != 1 || first[0].c.ID != "c3" {
			t.Errorf("%s: first %d, others %d: the container with the only copy is started together with those that use it", kind, len(first), len(others))
		}
	}
}
