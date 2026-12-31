package facts

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/abd-ulbasit/kernel-swap/internal/node"
)

// The list is written here again, so that a file dropped from the code is missed.
func TestEveryCgroupFile(t *testing.T) {
	for _, name := range []string{"cpu.weight", "cpu.max", "cpu.idle", "memory.max", "memory.high", "memory.low",
		"memory.min", "memory.swap.max", "memory.oom.group", "pids.max", "cpuset.cpus", "cpuset.mems", "cgroup.freeze"} {
		w := newWorld(t)
		file := "sys/fs/cgroup/" + w.pod(t, "postgres").Containers[1].Cgroup + "/" + name
		w.write(t, file, "1\n")
		before := w.take(t)
		w.write(t, file, "2\n")
		expect(t, Compare(before, w.take(t)), []string{".scope/" + name})
	}
}

func TestWindowLimit(t *testing.T) {
	for window, want := range map[string]string{"5": "ESTAB wscale:9,9 window small",
		"2047": "ESTAB wscale:9,9 window small", "2048": "ESTAB wscale:9,9"} {
		got, err := parseSS([]byte("tcp ESTAB 0 0 a:1 b:2 wscale:9,9 rcv_wnd:"+window+"\n"), true)
		if err != nil || got["tcp/a:1>b:2"] != want {
			t.Errorf("window %s: %q, %v", window, got["tcp/a:1>b:2"], err)
		}
	}
}

func TestAddedTwiceIsAnError(t *testing.T) {
	out := Facts{}
	if err := add(out, "k", "1"); err != nil {
		t.Fatal(err)
	}
	if err := add(out, "k", "2"); err == nil || out["k"] != "1" {
		t.Error(err, out)
	}
	for name, err := range map[string]error{
		"socket": second(parseSS([]byte("tcp ESTAB 0 0 a b\ntcp ESTAB 0 0 a b\n"), true)),
		"nat":    second(parseConntrack([]byte(snat + snat))),
	} {
		if err == nil {
			t.Errorf("%s twice: no error", name)
		}
	}
}

func second(_ map[string]string, err error) error { return err }

func expect(t *testing.T, got []Change, want []string) {
	t.Helper()
	if len(got) != len(want) {
		t.Fatalf("%d changes, want %d: %q", len(got), len(want), got)
	}
	for i, c := range got {
		if !strings.Contains(c.Key, want[i]) {
			t.Errorf("change %q, want %s", c, want[i])
		}
	}
}

// A new container ID shows in its own line. The cgroup scope carries the ID, so its lines move too.
func TestChangedContainerID(t *testing.T) {
	w := newWorld(t)
	before := w.take(t)
	i := slices.IndexFunc(w.n.Pods, func(p node.Pod) bool { return p.Name == "postgres-0" })
	c := &w.n.Pods[i].Containers[1]
	old, new := c.ID, strings.Repeat("ab", 32)
	oldScope := filepath.Join(w.l.Root, "sys/fs/cgroup", c.Cgroup)
	c.ID, c.Cgroup = new, strings.Replace(c.Cgroup, old, new, 1)
	if err := os.Rename(oldScope, strings.Replace(oldScope, old, new, 1)); err != nil {
		t.Fatal(err)
	}
	ids := 0
	for _, ch := range Compare(before, w.take(t)) {
		if ch.Key == pgKey+"container/postgres/id" && ch.Before == old && ch.After == new {
			ids++
		} else if !strings.Contains(ch.Key, old+".scope/") && !strings.Contains(ch.Key, new+".scope/") {
			t.Errorf("unexpected change %q", ch)
		}
	}
	if ids != 1 {
		t.Error("the ID line did not change")
	}
}

func dropLine(t *testing.T, w *world, path, part string) {
	t.Helper()
	text := w.outputs["iptables-legacy-save"]
	if path != "" {
		data, err := os.ReadFile(filepath.Join(w.l.Root, path))
		if err != nil {
			t.Fatal(err)
		}
		text = string(data)
	}
	lines := strings.Split(text, "\n")
	i := slices.IndexFunc(lines, func(l string) bool { return strings.Contains(l, part) && !strings.Contains(l, "nfacct") })
	if i < 0 {
		t.Fatalf("no line with %q", part)
	}
	text = strings.Join(slices.Delete(lines, i, i+1), "\n")
	if path == "" {
		w.outputs["iptables-legacy-save"] = text
	} else {
		w.write(t, path, text)
	}
}

func appendTo(t *testing.T, w *world, path, line string) {
	t.Helper()
	data, err := os.ReadFile(filepath.Join(w.l.Root, path))
	if err != nil {
		t.Fatal(err)
	}
	w.write(t, path, string(data)+line)
}
