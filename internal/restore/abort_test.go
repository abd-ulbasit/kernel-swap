package restore

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/abd-ulbasit/kernel-swap/internal/node"
)

func TestAbortWaitsUntilTheProcessesAreGone(t *testing.T) {
	const group = "/sys/fs/cgroup/kubepods.slice"
	for name, c := range map[string]struct {
		do func(*testing.T, *world)
		ok bool
	}{
		"nothing was started":        {func(t *testing.T, w *world) { must(t, os.RemoveAll(w.l.Path(group))) }, true},
		"systemd removed the group":  {func(t *testing.T, w *world) { must(t, os.Remove(w.l.Path(group+"/cgroup.events"))) }, true},
		"no cgroup.kill, Linux 5.13": {func(t *testing.T, w *world) { must(t, os.Remove(w.l.Path(group+"/cgroup.kill"))) }, false},
		"one cannot be killed":       {func(t *testing.T, w *world) { put(t, w.l.Path(group+"/cgroup.events"), "populated 1\nfrozen 0\n") }, false},
		"cannot be looked at": {func(t *testing.T, w *world) {
			must(t, os.Remove(w.l.Path(group+"/cgroup.events")))
			must(t, os.Mkdir(w.l.Path(group+"/cgroup.events"), 0o755))
		}, false},
	} {
		w := newWorld(t)
		must(t, w.restore())
		c.do(t, w)
		if err := w.abort(); (err == nil) != c.ok {
			t.Errorf("%s: %v", name, err)
		}
	}
}

// Whoever can still start a process goes first, or it does so after the kill.
func TestAbortKillsTheStartersFirst(t *testing.T) {
	w := newWorld(t)
	must(t, w.restore())
	kill := w.l.Path("/sys/fs/cgroup/kubepods.slice/cgroup.kill")
	killedBefore := false
	w.before = func(event string) {
		if strings.Contains(event, "pkill") {
			killedBefore = get(kill) == "1"
			for _, who := range []string{"[c]ontainerd-shim-runc-v2 -namespace k8s.io", "[r]unc --root /run/containerd", "[c]riu "} {
				if !strings.Contains(event, who) {
					t.Errorf("%q goes on: %s", who, event)
				}
			}
		}
	}
	must(t, w.abort())
	if killedBefore || get(kill) != "1" || w.at("pkill") < 0 {
		t.Errorf("pods killed before their starters: %v, killed at all: %q", killedBefore, get(kill))
	}
}

// Two containers of one pod talk to each other over loopback. The first one back must not get a
// reset because the second one is not there yet.
func TestLoopbackWaitsForAllContainersOfAPod(t *testing.T) {
	w := newWorld(t)
	p := &w.p.Node.Pods[0]
	second := node.Container{ID: "c3", Kind: "container", Cgroup: "kubepods.slice/p.slice/c3.scope", Name: "proxy", Bundle: filepath.Join(w.l.Tasks(), "c3"),
		Stdout: w.l.Path("/io/c3-out"), Stderr: w.l.Path("/io/c3-err"), Pid: 109}
	p.Containers = append(p.Containers, second)
	w.pids["c3"] = 600
	const line = "nsenter --net=/run/netns/cni-a nft -f -"
	var inputs []string
	w.before = func(event string) {
		if event == line {
			inputs = append(inputs, w.stdin[line])
		}
	}
	must(t, w.restore())
	first := slices.Index(w.events, line)
	last := len(w.events) - 1 - slices.Index(reversed(w.events), line)
	if len(inputs) != 2 || !strings.Contains(inputs[0], `iifname "lo" drop`) || strings.Contains(inputs[1], "drop") || !strings.Contains(inputs[1], "delete table") {
		t.Fatalf("%q", inputs)
	}
	for _, c := range []string{"start c1 ", "start c3 "} {
		if w.at(c) < first || w.at(c) > last {
			t.Errorf("%s runs while loopback is open: %d is not between %d and %d", c, w.at(c), first, last)
		}
	}
	if w.at("cni-b nft") >= 0 {
		t.Error("a pod with one container needs no block")
	}
}

func reversed(in []string) []string {
	out := slices.Clone(in)
	slices.Reverse(out)
	return out
}
