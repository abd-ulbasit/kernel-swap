package facts

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"

	"github.com/abd-ulbasit/kernel-swap/internal/node"
)

// processes lists what runs in the container: each process by its number inside the pod, and how many.
func (t taker) processes(out Facts, base, cgroup string) error {
	pids, err := cgroupPids(t.l.Path("/sys/fs/cgroup/" + cgroup))
	if err != nil {
		return err
	}
	count := 0
	for _, pid := range pids {
		inPod, command, err := t.process(pid)
		// It ended after the list was read. It is not there, so it is not counted.
		if errors.Is(err, fs.ErrNotExist) || errors.Is(err, syscall.ESRCH) {
			continue
		}
		if err != nil {
			return err
		}
		out[base+"process/"+inPod] = command
		count++
	}
	out[base+"processes"] = strconv.Itoa(count)
	return nil
}

// cgroupPids reads cgroup.procs of the group and of every group below it.
func cgroupPids(dir string) ([]string, error) {
	var pids []string
	err := filepath.WalkDir(dir, func(path string, d fs.DirEntry, err error) error {
		if err != nil || !d.IsDir() {
			return err
		}
		data, err := os.ReadFile(filepath.Join(path, "cgroup.procs"))
		pids = append(pids, strings.Fields(string(data))...)
		return err
	})
	return pids, err
}

func (t taker) process(pid string) (inPod, command string, err error) {
	dir := t.l.Path("/proc/" + pid)
	status, err := os.ReadFile(filepath.Join(dir, "status"))
	if err != nil {
		return "", "", err
	}
	if inPod, err = parseStatus(status); err != nil {
		return "", "", fmt.Errorf("%s/status: %w", dir, err)
	}
	line, err := os.ReadFile(filepath.Join(dir, "cmdline"))
	if err != nil {
		return "", "", err
	}
	// Words end in NUL. Programs that rename themselves leave extra ones, or spaces.
	command = strings.ReplaceAll(strings.TrimRight(string(line), "\x00 "), "\x00", " ")
	return inPod, command, nil
}

// parseStatus finds the process number in the innermost namespace: the last one of the NSpid line.
func parseStatus(data []byte) (string, error) {
	for _, line := range strings.Split(string(data), "\n") {
		if rest, ok := strings.CutPrefix(line, "NSpid:"); ok {
			f := strings.Fields(rest)
			if len(f) > 0 {
				return f[len(f)-1], nil
			}
		}
	}
	return "", errors.New("no NSpid line")
}

// mounts lists what the container sees mounted. A second mount on one target gets "#2".
func (t taker) mounts(out Facts, base string, pid int) error {
	file := t.l.Path(fmt.Sprintf("/proc/%d/mountinfo", pid))
	data, err := os.ReadFile(file)
	if err != nil {
		return err
	}
	mounts, err := node.ParseMountinfo(data)
	if err != nil {
		return fmt.Errorf("%s: %w", file, err)
	}
	seen := map[string]int{}
	for _, m := range mounts {
		key := base + "mount" + m.Target
		seen[m.Target]++
		if n := seen[m.Target]; n > 1 {
			key += "#" + strconv.Itoa(n)
		}
		out[key] = "type=" + m.Type + " options=" + m.Options + " root=" + m.Root
	}
	return nil
}
