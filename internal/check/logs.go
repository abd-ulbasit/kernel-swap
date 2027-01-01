package check

import (
	"fmt"
	"path"
	"slices"
	"strings"

	"github.com/abd-ulbasit/kernel-swap/internal/node"
)

// openLogs finds files of the machine's /var/log that the container has open. CRIU does not restore
// a file whose size changed, and these logs grow after the save: this tool writes to the kernel log
// too, which a syslog program copies there. Only k3s writes below /var/log/pods and containers.
func openLogs(h *hostMounts, l node.Layout, c node.Container) ([]string, error) {
	mounts, err := node.ConfigMounts(c)
	if err != nil {
		return nil, err
	}
	pids, err := node.CgroupPids(l, c.Cgroup)
	if err != nil {
		return nil, err
	}
	var out []string
	for _, pid := range pids {
		files, err := openFiles(l, pid)
		if err != nil && !gone(l, pid, err) {
			return nil, fmt.Errorf("list the open files of process %d: %w", pid, err)
		}
		for _, file := range files {
			if growingLog(h.origin(machinePath(mounts, file))) {
				out = append(out, "it has "+file+" open, which is in the machine's /var/log and may go on growing")
			}
		}
	}
	slices.Sort(out)
	return slices.Compact(out), nil
}

// machinePath turns a path as the container sees it into the machine's, by the mount with the longest
// destination above it. "" if the file is on no mount, or is no path.
func machinePath(mounts []node.ConfigMount, file string) string {
	var longest, out string
	for _, m := range mounts {
		to := path.Clean(m.Destination)
		rest, below := strings.CutPrefix(file, strings.TrimSuffix(to, "/")+"/")
		if file == to {
			rest, below = "", true
		}
		if below && len(to) >= len(longest) {
			longest, out = to, path.Join(m.Source, rest)
		}
	}
	return out
}

func growingLog(file string) bool {
	return strings.HasPrefix(file, "/var/log/") &&
		!strings.HasPrefix(file, "/var/log/pods/") && !strings.HasPrefix(file, "/var/log/containers/")
}
