package restore

import (
	"os"
	"os/exec"
	"strconv"
	"strings"
	"testing"
	"time"
)

// A program that runs early can take a file lock that one of the missing ones held, and write where
// that one is half way through a change. Nobody would notice: CRIU then waits for the lock.
func TestNoProgramRunsBeforeAllAreBack(t *testing.T) {
	w := newWorld(t)
	must(t, w.restore())
	if len(w.early) > 0 {
		t.Errorf("these ran while others were missing: %q", w.early)
	}
	for _, id := range []string{"c1", "c2"} {
		if got := get(w.group(id, "cgroup.freeze")); got != "0" {
			t.Errorf("%s was not woken: %q", id, got)
		}
	}
	// Later restores on this machine are not ours to stop.
	if exists(w.l.Path(Asleep)) {
		t.Error("the mark is still there")
	}
}

// One that ran already may have done harm. Then the pods start again, and nobody calls it a good swap.
func TestAProgramThatRanEarlyIsAnError(t *testing.T) {
	w := newWorld(t)
	w.deaf = true
	if err := w.restore(); err == nil || !strings.Contains(err.Error(), "default/a") || !strings.Contains(err.Error(), ScriptPath) {
		t.Errorf("got %v", err)
	}
	must(t, w.abort())
	if exists(w.l.Path(Asleep)) {
		t.Error("the mark is still there after all was taken down")
	}
}

func TestAProgramThatDoesNotFallAsleepIsAnError(t *testing.T) {
	old := patience
	patience = 50 * time.Millisecond
	defer func() { patience = old }()
	w := newWorld(t)
	w.before = func(event string) {
		if strings.HasPrefix(event, "systemctl set-property") {
			os.WriteFile(w.group("c2", "cgroup.events"), []byte("populated 1\nfrozen 0\n"), 0o600)
		}
	}
	if err := w.restore(); err == nil || !strings.Contains(err.Error(), "default/b") {
		t.Errorf("got %v", err)
	}
}

// Every one is woken also when one of them cannot be.
func TestOneThatCannotBeWokenDoesNotKeepTheOthers(t *testing.T) {
	w := newWorld(t)
	w.before = func(event string) {
		if strings.HasPrefix(event, "systemctl set-property") {
			os.Chmod(w.group("c1", "cgroup.freeze"), 0o400)
		}
	}
	if err := w.restore(); err == nil || !strings.Contains(err.Error(), "default/a") {
		t.Errorf("got %v", err)
	}
	if got := get(w.group("c2", "cgroup.freeze")); got != "0" {
		t.Errorf("c2: %q", got)
	}
}

// script runs the real script with the paths of a test folder.
func script(t *testing.T, root, action string, pid int) {
	t.Helper()
	text := Script
	for _, dir := range []string{"/proc/", "/sys/fs/", "/run/"} {
		text = strings.ReplaceAll(text, dir, root+dir)
	}
	cmd := exec.Command("sh", "-c", text)
	cmd.Env = append(os.Environ(), "CRTOOLS_SCRIPT_ACTION="+action, "CRTOOLS_INIT_PID="+strconv.Itoa(pid))
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("%v: %s", err, out)
	}
}

// scriptWorld has a container with its first process 50, and CRIU as 7 in the same group.
func scriptWorld(t *testing.T) (root, group string) {
	root = t.TempDir()
	group = root + "/sys/fs/cgroup/kubepods.slice/c1.scope"
	put(t, root+Asleep, "")
	put(t, root+"/proc/50/cgroup", "0::/kubepods.slice/c1.scope\n")
	put(t, group+"/cgroup.procs", "7\n50\n51\n")
	put(t, group+"/cgroup.freeze", "0\n")
	put(t, root+"/sys/fs/cgroup/cgroup.procs", "")
	for pid, ns := range map[string]string{"self": "host", "7": "host", "50": "pod", "51": "pod"} {
		put(t, root+"/ns/"+ns, "")
		must(t, os.MkdirAll(root+"/proc/"+pid+"/ns", 0o755))
		must(t, os.Symlink(root+"/ns/"+ns, root+"/proc/"+pid+"/ns/pid"))
	}
	return root, group
}

func TestTheScriptPutsTheContainerToSleep(t *testing.T) {
	root, group := scriptWorld(t)
	script(t, root, "pre-resume", 50)
	if got := strings.TrimSpace(get(group + "/cgroup.freeze")); got != "1" {
		t.Errorf("freeze: %q", got)
	}
	// CRIU is started inside the group. If it stayed, it would stop itself and never end.
	if got := strings.TrimSpace(get(root + "/sys/fs/cgroup/cgroup.procs")); got != "7" {
		t.Errorf("moved out: %q, want only CRIU", got)
	}
}

// CRIU calls it at a dozen other moments, and for others than us.
func TestTheScriptDoesNothingElse(t *testing.T) {
	for name, change := range map[string]struct {
		action string
		mark   bool
	}{"another moment": {"post-restore", true}, "not our restore": {"pre-resume", false}} {
		root, group := scriptWorld(t)
		if !change.mark {
			must(t, os.Remove(root+Asleep))
		}
		script(t, root, change.action, 50)
		if got := strings.TrimSpace(get(group + "/cgroup.freeze")); got != "0" {
			t.Errorf("%s: freeze %q", name, got)
		}
	}
}
