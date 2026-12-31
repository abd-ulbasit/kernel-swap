package facts

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"syscall"

	"github.com/abd-ulbasit/kernel-swap/internal/node"
)

// processes lists what runs in the container: each process by its number inside the pod, and how many.
func (t taker) processes(out Facts, base, cgroup string) error {
	pids, err := node.CgroupPids(t.l, cgroup)
	if err != nil {
		return err
	}
	count := 0
	for _, pid := range pids {
		inPod, command, err := t.process(strconv.Itoa(pid))
		// It ended after the list was read. It is not there, so it is not counted.
		if errors.Is(err, fs.ErrNotExist) || errors.Is(err, syscall.ESRCH) {
			continue
		}
		if err != nil {
			return err
		}
		if err := add(out, base+"process/"+inPod, strconv.Quote(command)); err != nil {
			return err
		}
		count++
	}
	return add(out, base+"processes", strconv.Itoa(count))
}

// output says what the container's first process prints to: "pipe" goes to the pod's log, "/dev/null"
// goes nowhere, and nothing else about the pod would show that.
func (t taker) output(out Facts, base string, pid int) error {
	for fd, name := range map[int]string{1: "stdout", 2: "stderr"} {
		target, err := os.Readlink(t.l.Path(fmt.Sprintf("/proc/%d/fd/%d", pid, fd)))
		if errors.Is(err, fs.ErrNotExist) {
			target, err = "closed", nil
		}
		if err != nil {
			return err
		}
		kind, _, _ := strings.Cut(target, ":[") // the number after it is another one after a restore
		if err := add(out, base+"output/"+name, kind); err != nil {
			return err
		}
	}
	return nil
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

// parseStatus gives the process's numbers in the namespaces below the host's, from the NSpid line.
// All of them: two nested namespaces may each have a process 1. A process in the host's own
// namespace has only the one number.
func parseStatus(data []byte) (string, error) {
	for _, line := range strings.Split(string(data), "\n") {
		if rest, ok := strings.CutPrefix(line, "NSpid:"); ok {
			f := strings.Fields(rest)
			if len(f) > 0 {
				return strings.Join(f[min(1, len(f)-1):], "."), nil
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
		source := m.Source
		if strings.HasPrefix(source, "/dev/") {
			source = "a disk" // the kernel gives out names such as sda in any order. root= tells which one it is
		}
		value := "type=" + m.Type + " source=" + source + " options=" + chosen(m.Options) + " root=" + m.Root
		if masked(m) {
			value = "hidden behind /dev/null"
		}
		if err := add(out, key, value); err != nil {
			return err
		}
	}
	return nil
}

// masked: runc hides files such as /proc/keys behind the null device. It takes the container's own,
// and CRIU the host's after a restore. Both hide the file.
func masked(m node.Mount) bool {
	return m.Root == "/null" && (m.Type == "tmpfs" || m.Type == "devtmpfs")
}

// chosen keeps the mount options that change what a program may do or see. The rest is the
// kernel's own wording, which another kernel may change.
func chosen(options string) string {
	var out []string
	for _, o := range strings.Split(options, ",") {
		name, _, _ := strings.Cut(o, "=")
		if slices.Contains([]string{"ro", "rw", "nosuid", "nodev", "noexec", "size", "mode", "uid", "gid"}, name) {
			out = append(out, o)
		}
	}
	return strings.Join(out, ",")
}
