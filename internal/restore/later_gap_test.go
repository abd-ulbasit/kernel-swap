package restore

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/abd-ulbasit/kernel-swap/internal/node"
	"github.com/abd-ulbasit/kernel-swap/internal/save"
)

// A pod with one container comes first. The pod after it has two and must still be protected.
func TestAPodAfterASingleContainerPodIsStillProtected(t *testing.T) {
	w := newWorld(t)
	p := &w.p.Node.Pods[1]
	p.Containers = append(p.Containers, node.Container{ID: "c3", Kind: "container", Cgroup: "kubepods.slice/p.slice/c3.scope", Pid: 202,
		Bundle: filepath.Join(w.l.Tasks(), "c3"), Stdout: w.l.Path("/io/c3-out"), Stderr: w.l.Path("/io/c3-err")})
	w.pids["c3"] = 600
	// Its images hold what it shares with c2, so it must be there first: see save.ipcOnce.
	for _, id := range []string{"c1", "c3"} {
		put(t, filepath.Join(w.dir, "images", id, "ipcns-shm-9.img"), "")
	}
	must(t, w.restore())
	if w.at("start c2 ") < w.at("start c3 ") || w.at("start c2 ") < w.at("start c1 ") {
		t.Errorf("c2 did not wait for what it shares: %q", w.events)
	}
	if w.at("cni-b nft") < 0 {
		t.Errorf("what pod b sends to itself was never blocked: %q", w.events)
	}
}

// Pod a had no connections to save. Those of pod b must still be loaded.
func TestConnectionsOfLaterPodsAreLoadedWhenAnEarlierPodHasNone(t *testing.T) {
	w := newWorld(t)
	must(t, os.Remove(filepath.Join(w.dir, save.PodConntrackFile("cni-a"))))
	put(t, filepath.Join(w.dir, save.PodConntrackFile("cni-b")), "-A -p tcp\n")
	must(t, w.restore())
	want := "nsenter --net=/run/netns/cni-b conntrack -R " + filepath.Join(w.dir, save.PodConntrackFile("cni-b"))
	if w.at(want) < 0 {
		t.Errorf("the connections of pod b were not loaded: %q", w.events)
	}
}
