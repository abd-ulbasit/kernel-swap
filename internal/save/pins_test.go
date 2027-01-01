package save

import (
	"path/filepath"
	"testing"
)

func (w *world) thread(t *testing.T, pid, tid, inPod, cpus string) {
	t.Helper()
	put(t, w.l.Path("/proc/"+pid+"/task/"+tid+"/status"), "Pid:\t"+tid+"\nNSpid:\t"+tid+"\t"+inPod+"\nCpus_allowed_list:\t"+cpus+"\n")
}

// CRIU does not know on which CPUs a thread may run. Without this a database that tied its threads to
// CPUs comes back with all of them on all CPUs, and nobody hears of it.
func TestThreadsTiedToCPUsAreSaved(t *testing.T) {
	w := newWorld(t)
	groups := w.l.Path("/sys/fs/cgroup/kubepods.slice/p.slice/")
	put(t, groups+"/c1.scope/cgroup.procs", "50\n")
	w.thread(t, "50", "50", "1", "0-3")
	w.thread(t, "50", "51", "2", "2")
	// The group of c2 has limits of its own, and all its threads just follow them.
	put(t, groups+"/c2.scope/cgroup.procs", "60\n")
	put(t, groups+"/c2.scope/cpuset.cpus.effective", "1\n")
	w.thread(t, "60", "60", "1", "1")
	// The sandbox has no limits of its own. Those of its pod count, and not those of the machine.
	put(t, groups+"/cpuset.cpus.effective", "0-3\n")
	put(t, w.l.Path("/sys/fs/cgroup/cpuset.cpus.effective"), "0-7\n")
	put(t, groups+"/s1.scope/cgroup.procs", "40\n")
	w.thread(t, "40", "40", "1", "0-3")
	must(t, w.save(Options{}))
	if got := get(t, filepath.Join(w.dir, PinFile)); got != `{"c1":{"2":"2"}}` {
		t.Errorf("%s", got)
	}
}
