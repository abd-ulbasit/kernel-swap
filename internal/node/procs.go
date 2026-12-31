package node

import (
	"io/fs"
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

// CgroupPids lists the processes of the container's cgroup and of every group below it.
func CgroupPids(l Layout, cgroup string) ([]int, error) {
	var pids []int
	dir := l.Path("/sys/fs/cgroup/" + cgroup)
	err := filepath.WalkDir(dir, func(path string, d fs.DirEntry, err error) error {
		if err != nil || !d.IsDir() {
			return err
		}
		file := filepath.Join(path, "cgroup.procs")
		data, err := os.ReadFile(file)
		for _, word := range strings.Fields(string(data)) {
			pid, bad := strconv.Atoi(word)
			if bad != nil {
				return &os.PathError{Op: "read a process number from", Path: file, Err: bad}
			}
			pids = append(pids, pid)
		}
		return err
	})
	return pids, err
}
