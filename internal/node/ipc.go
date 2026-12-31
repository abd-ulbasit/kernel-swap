package node

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"strings"
	"syscall"
)

// HasSharedMemory reports whether a process of the container is attached to System V shared memory.
//
// Why it matters: the containers of a pod share such memory, and CRIU can only bring it back together
// with a container that is attached to it. See save.ipcOnce.
func HasSharedMemory(l Layout, c Container) (bool, error) {
	pids, err := CgroupPids(l, c.Cgroup)
	if err != nil {
		return false, err
	}
	for _, pid := range pids {
		data, err := os.ReadFile(l.Path(fmt.Sprintf("/proc/%d/maps", pid)))
		if errors.Is(err, fs.ErrNotExist) || errors.Is(err, syscall.ESRCH) {
			continue // it has ended
		}
		if err != nil {
			return false, err
		}
		if attached(data) {
			return true, nil
		}
	}
	return false, nil
}

// attached looks for a line of /proc/<pid>/maps with the name the kernel gives to such memory:
// "/SYSV" and the key.
func attached(maps []byte) bool {
	for line := range strings.Lines(string(maps)) {
		if f := strings.Fields(line); len(f) > 5 && strings.HasPrefix(f[5], "/SYSV") {
			return true
		}
	}
	return false
}
