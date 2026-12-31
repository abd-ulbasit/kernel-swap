package facts

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"
)

func TestTakingTwiceGivesNoChange(t *testing.T) {
	w := newWorld(t)
	before := w.take(t)
	slices.Reverse(w.n.Pods)
	if c := Compare(before, w.take(t)); len(c) != 0 {
		t.Errorf("changes: %v", c)
	}
}

// calls is what one Take runs: per pod ss, addresses, routes, four saves and the sysctls;
// for the host conntrack, four saves and the bridge.
func calls(w *world) int { return 9*len(w.n.Pods) + 7 }

func TestOneCommandPerPodNetwork(t *testing.T) {
	w := newWorld(t)
	f := w.fake()
	if _, err := Take(context.Background(), f, w.l, w.n); err != nil {
		t.Fatal(err)
	}
	if n := len(f.Calls()); n != calls(w) {
		t.Errorf("%d commands", n)
	}
}

func TestHostNetworkPodHasNoNetworkFacts(t *testing.T) {
	w := newWorld(t)
	w.n.Pods[1].HostNetwork, w.n.Pods[1].NetNS = true, ""
	for key := range w.take(t) {
		if strings.HasPrefix(key, pgKey+"net/") || strings.HasPrefix(key, pgKey+"listen/") {
			t.Errorf("took %s", key)
		}
	}
}

// Every command and file that fails must fail Take: a fact left out looks like nothing changed.
func TestNothingFailsSilently(t *testing.T) {
	w := newWorld(t)
	for i := 1; i <= calls(w); i++ {
		f := w.fake()
		f.FailNth(i, errors.New("broke"))
		if _, err := Take(context.Background(), f, w.l, w.n); err == nil {
			t.Errorf("call %d failed, Take did not", i)
		}
	}
	for _, path := range []string{
		"proc/9014/mountinfo", "proc/9176/status", "proc/9176/cmdline", "sys/devices/system/cpu/online",
		"sys/fs/cgroup/" + pgSlice,
	} {
		w := newWorld(t)
		full := filepath.Join(w.l.Root, path)
		// A folder where a file should be, or a file where a folder should be: not "it is not there".
		if err := os.RemoveAll(full); err != nil {
			t.Fatal(err)
		}
		if strings.HasSuffix(path, ".slice") {
			w.write(t, path, "")
		} else if err := os.Mkdir(full, 0o755); err != nil {
			t.Fatal(err)
		}
		_, err := Take(context.Background(), w.fake(), w.l, w.n)
		if err == nil || !strings.Contains(err.Error(), filepath.Base(path)) {
			t.Errorf("%s: error %v", path, err)
		}
	}
}

func TestSameNameTwiceIsAnError(t *testing.T) {
	w := newWorld(t)
	w.n.Pods = append(w.n.Pods, w.n.Pods[1])
	if _, err := Take(context.Background(), w.fake(), w.l, w.n); err == nil {
		t.Error("two pods with one name: no error")
	}
}

// A process that ended between the list and the read is simply not there.
func TestEndedProcessIsNotCounted(t *testing.T) {
	w := newWorld(t)
	if err := os.RemoveAll(filepath.Join(w.l.Root, "proc/9176")); err != nil {
		t.Fatal(err)
	}
	if got := w.take(t)[pgKey+"container/postgres/processes"]; got != "7" {
		t.Errorf("processes = %s", got)
	}
}

func TestProcessInASubGroupIsCounted(t *testing.T) {
	w := newWorld(t)
	cg := "sys/fs/cgroup/" + w.pod(t, "postgres").Containers[1].Cgroup
	w.replace(t, cg+"/cgroup.procs", "9176\n", "")
	w.write(t, cg+"/child/cgroup.procs", "9176\n")
	if got := w.take(t)[pgKey+"container/postgres/processes"]; got != "8" {
		t.Errorf("processes = %s", got)
	}
}

func TestCompare(t *testing.T) {
	got := Compare(Facts{"a": "1", "b": "", "c": "x", "same": "s"}, Facts{"a": "2", "d": "", "c": "x", "same": "s"})
	want := []Change{{"a", "1", "2"}, {"b", "", "(missing)"}, {"d", "(missing)", ""}}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("got %q", got)
	}
}
