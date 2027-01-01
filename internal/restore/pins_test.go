package restore

import (
	"errors"
	"path/filepath"
	"strings"
	"testing"

	"github.com/abd-ulbasit/kernel-swap/internal/save"
)

// pinned has one program with two threads, of which the second was tied to CPU 2.
func pinned(t *testing.T) *world {
	w := newWorld(t)
	put(t, filepath.Join(w.dir, save.PinFile), `{"c1":{"2":"2"}}`)
	put(t, w.group("c1", "cgroup.procs"), "950\n")
	for tid, inPod := range map[string]string{"950": "1", "951": "2"} {
		put(t, w.l.Path("/proc/950/task/"+tid+"/status"), "Pid:\t"+tid+"\nNSpid:\t"+tid+"\t"+inPod+"\nCpus_allowed_list:\t0-3\n")
	}
	return w
}

func TestThreadsAreTiedToTheirCPUsAgain(t *testing.T) {
	w := pinned(t)
	asleep := ""
	w.before = func(event string) {
		if strings.HasPrefix(event, "taskset") {
			asleep = get(w.group("c1", "cgroup.freeze"))
		}
	}
	must(t, w.restore())
	if w.at("taskset --pid --cpu-list 2 951") < 0 || w.at("2 950") >= 0 {
		t.Errorf("%q", w.events)
	}
	if asleep != "1" {
		t.Errorf("it ran already on CPUs that it had left to others: %q", asleep)
	}
}

func TestAThreadThatCannotBeTiedIsAnError(t *testing.T) {
	w := pinned(t)
	w.fail = "taskset"
	if err := w.restore(); !errors.Is(err, boom) || !strings.Contains(err.Error(), "default/a") {
		t.Errorf("got %v", err)
	}
	w = pinned(t)
	put(t, filepath.Join(w.dir, save.PinFile), `{"c1":{"2":"2","3":"1"}}`)
	if err := w.restore(); err == nil || !strings.Contains(err.Error(), "2 threads were tied to CPUs, and only 1 of them are back") {
		t.Errorf("got %v", err)
	}
}
