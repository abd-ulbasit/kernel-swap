package check

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"os"
	"slices"
	"strconv"
	"strings"
	"syscall"
	"time"

	"github.com/abd-ulbasit/kernel-swap/internal/node"
)

// A health check by exec is gone within this time. What is still there was started to stay.
const (
	looks     = 7
	lookPause = 500 * time.Millisecond
)

// pause waits, or returns early with the context's error. Tests replace it.
var pause = func(ctx context.Context, d time.Duration) error {
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-time.After(d):
		return nil
	}
}

// memoryReasons: System V shared memory can come back with one container only. See save.ipcOnce.
func memoryReasons(l node.Layout, p node.Pod) ([]string, error) {
	programs := p.Programs()
	if len(programs) < 2 {
		return nil, nil
	}
	var with []string
	for _, c := range programs {
		yes, err := node.HasSharedMemory(l, c)
		if err != nil {
			return nil, err
		}
		if yes {
			with = append(with, c.Name)
		}
	}
	if len(with) < 2 {
		return nil, nil
	}
	return []string{"containers " + strings.Join(with, " and ") + " are attached to System V shared memory, and only one container of a pod can bring that back"}, nil
}

func processReasons(ctx context.Context, l node.Layout, p node.Pod) ([]string, error) {
	reasons, err := ringReasons(l, p)
	if err != nil {
		return nil, err
	}
	more, err := execReasons(ctx, l, p)
	return append(reasons, more...), err
}

// podPids lists every process of every container of the pod, with the container's name.
func podPids(l node.Layout, p node.Pod) (map[int]string, error) {
	out := map[int]string{}
	for _, c := range p.Containers {
		pids, err := node.CgroupPids(l, c.Cgroup)
		if err != nil {
			return nil, err
		}
		name := "container " + c.Name
		if c.Kind == "sandbox" {
			name = "the sandbox"
		}
		for _, pid := range pids {
			out[pid] = name
		}
	}
	return out, nil
}

// gone reports whether the error only says that the process has ended.
func gone(l node.Layout, pid int, err error) bool {
	_, statErr := os.Stat(l.Path(fmt.Sprintf("/proc/%d/status", pid)))
	return errors.Is(err, syscall.ESRCH) || errors.Is(err, fs.ErrNotExist) && errors.Is(statErr, fs.ErrNotExist)
}

// ringReasons looks for io_uring among the open files: CRIU cannot save one.
func ringReasons(l node.Layout, p node.Pod) ([]string, error) {
	pids, err := podPids(l, p)
	if err != nil {
		return nil, err
	}
	var out []string
	for pid, name := range pids {
		files, err := openFiles(l, pid)
		if err != nil && !gone(l, pid, err) {
			return nil, err
		}
		if slices.Contains(files, "anon_inode:[io_uring]") {
			out = append(out, fmt.Sprintf("%s: process %d uses io_uring, which cannot be saved", name, pid))
		}
	}
	slices.Sort(out)
	return out, nil
}

// lasting looks several times and keeps what was there each time. What is read from a running pod comes
// from several moments: something that just ends can look as if it did not belong there.
func lasting[K comparable](ctx context.Context, look func() (map[K]string, error)) (map[K]string, error) {
	stayed, err := look()
	for i := 1; err == nil && len(stayed) > 0 && i < looks; i++ {
		if err = pause(ctx, lookPause); err != nil {
			break
		}
		var now map[K]string
		now, err = look()
		maps.DeleteFunc(stayed, func(key K, _ string) bool { _, ok := now[key]; return !ok })
	}
	return stayed, err
}

// execReasons refuses a process that was started in the pod from outside and stays, as by
// "kubectl exec": CRIU saves a container from its first process down, and this one hangs elsewhere.
func execReasons(ctx context.Context, l node.Layout, p node.Pod) ([]string, error) {
	stayed, err := lasting(ctx, func() (map[int]string, error) { return fromOutside(l, p) })
	if err != nil {
		return nil, err
	}
	var out []string
	for pid, name := range stayed {
		command, err := os.ReadFile(l.Path(fmt.Sprintf("/proc/%d/cmdline", pid)))
		if err != nil && !gone(l, pid, err) {
			return nil, err
		}
		words := strings.ReplaceAll(strings.TrimRight(string(command), "\x00"), "\x00", " ")
		out = append(out, fmt.Sprintf("%s: process %d (%q) was started from outside, as by kubectl exec: close that shell", name, pid, words))
	}
	slices.Sort(out)
	return out, nil
}

// fromOutside lists the processes whose parent is not in the pod. A container's first process is
// one, and left out. An exec'd one is another: its parent is the container's shim. Children whose
// parent ended go to a process inside the pod.
func fromOutside(l node.Layout, p node.Pod) (map[int]string, error) {
	pids, err := podPids(l, p)
	if err != nil {
		return nil, err
	}
	first := map[int]bool{}
	for _, c := range p.Containers {
		first[c.Pid] = true
	}
	out := map[int]string{}
	for pid, name := range pids {
		if first[pid] {
			continue
		}
		status, err := readStatus(l, pid)
		if err != nil {
			if gone(l, pid, err) {
				continue
			}
			return nil, err
		}
		parent, err := strconv.Atoi(status["PPid"])
		if err != nil {
			return nil, fmt.Errorf("process %d: no parent in its status: %w", pid, err)
		}
		if _, inside := pids[parent]; !inside {
			out[pid] = name
		}
	}
	return out, nil
}

// readStatus gives the lines of /proc/<pid>/status by name.
func readStatus(l node.Layout, pid int) (map[string]string, error) {
	data, err := os.ReadFile(l.Path(fmt.Sprintf("/proc/%d/status", pid)))
	if err != nil {
		return nil, err
	}
	out := map[string]string{}
	for _, line := range strings.Split(string(data), "\n") {
		if name, value, ok := strings.Cut(line, ":"); ok {
			out[name] = strings.TrimSpace(value)
		}
	}
	return out, nil
}
