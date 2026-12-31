package restore

import (
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"syscall"
	"testing"
)

// The kernel says no to a cgroup setting when it is written, not when the file is opened.
// A file size limit of zero does the same to a plain file. The limit is set in a process of its
// own, so that no other test writes under it.
func TestSettingTheKernelRefusesIsAnError(t *testing.T) {
	if file := os.Getenv("NO_WRITE_FILE"); file != "" {
		signal.Ignore(syscall.SIGXFSZ)
		var limit syscall.Rlimit
		must(t, syscall.Getrlimit(syscall.RLIMIT_FSIZE, &limit))
		limit.Cur = 0
		must(t, syscall.Setrlimit(syscall.RLIMIT_FSIZE, &limit))
		if setValue(file, "157") == nil {
			t.Fatal("no error")
		}
		return
	}
	file := filepath.Join(t.TempDir(), "cpu.weight")
	put(t, file, "100\n")
	cmd := exec.Command(os.Args[0], "-test.run=^TestSettingTheKernelRefusesIsAnError$")
	cmd.Env = append(os.Environ(), "NO_WRITE_FILE="+file)
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Errorf("%v: %s", err, out)
	}
}
