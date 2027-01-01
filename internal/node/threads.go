package node

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
)

// Thread is one thread of a container. InPod is its number in the namespaces below the machine's, the
// same before and after a restore. CPUs are those it may run on, as the kernel writes them: "0-3,5".
type Thread struct {
	TID         int
	InPod, CPUs string
}

// Threads lists every thread of every process in the container's cgroup.
func Threads(l Layout, cgroup string) ([]Thread, error) {
	pids, err := CgroupPids(l, cgroup)
	if err != nil {
		return nil, err
	}
	var out []Thread
	for _, pid := range pids {
		dir := filepath.Join(l.Path("/proc"), strconv.Itoa(pid), "task")
		entries, err := os.ReadDir(dir)
		for _, e := range entries {
			data, readErr := os.ReadFile(filepath.Join(dir, e.Name(), "status"))
			if readErr == nil {
				var t Thread
				if t, readErr = parseThread(data); readErr != nil {
					readErr = fmt.Errorf("%s/%s/status: %w", dir, e.Name(), readErr)
				}
				out = append(out, t)
			}
			err = errors.Join(err, notEnded(readErr))
		}
		if err := notEnded(err); err != nil {
			return nil, err
		}
	}
	return out, nil
}

// notEnded drops the error that only says that a process or thread ended since it was listed.
func notEnded(err error) error {
	if errors.Is(err, fs.ErrNotExist) || errors.Is(err, syscall.ESRCH) {
		return nil
	}
	return err
}

func parseThread(data []byte) (Thread, error) {
	var t Thread
	for line := range strings.Lines(string(data)) {
		name, value, _ := strings.Cut(strings.TrimSpace(line), ":")
		switch name {
		case "Pid":
			n, err := strconv.Atoi(strings.TrimSpace(value))
			if err != nil {
				return Thread{}, err
			}
			t.TID = n
		case "NSpid":
			// The first number is the machine's own. All the others, because two nested namespaces may each
			// have a thread 1.
			if f := strings.Fields(value); len(f) > 1 {
				t.InPod = strings.Join(f[1:], ".")
			}
		case "Cpus_allowed_list":
			t.CPUs = strings.TrimSpace(value)
		}
	}
	if t.TID == 0 || t.InPod == "" || t.CPUs == "" {
		return Thread{}, fmt.Errorf("no Pid, NSpid of a pod or Cpus_allowed_list in %.200q", data)
	}
	return t, nil
}
