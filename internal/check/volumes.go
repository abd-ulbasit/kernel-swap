package check

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/abd-ulbasit/kernel-swap/internal/node"
)

const kubeletPods = "/var/lib/kubelet/pods/"

// volumeReasons looks at everything a container has mounted, and asks whether it will be there again.
func volumeReasons(l node.Layout, n node.Node, p node.Pod, c node.Container) ([]string, error) {
	var out []string
	// Only those of the overlay snapshotter are known here. One of another kind would just be missing.
	if !n.HasRootfs(c.ID) {
		out = append(out, "its root file system is not an overlay in k3s's own folder, and would not be mounted again")
	}
	mounts, err := readMountinfo(l, fmt.Sprintf("/proc/%d/mountinfo", c.Pid))
	if err != nil {
		return nil, err
	}
	host, err := hostMemory(l, n)
	if err != nil {
		return nil, err
	}
	for _, m := range mounts {
		if why := mountReason(m, host); why != "" {
			out = append(out, why)
		}
	}
	moved, err := movedVolumes(p, c)
	return append(out, moved...), err
}

func readMountinfo(l node.Layout, path string) ([]node.Mount, error) {
	file := l.Path(path)
	data, err := os.ReadFile(file)
	if err != nil {
		return nil, err
	}
	list, err := node.ParseMountinfo(data)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", file, err)
	}
	return list, nil
}

// hostMemory gives the machine's own file systems in memory: number to folder. Those of the pods are
// saved and made again. What else is in memory, such as a folder in /run, is gone after the jump.
func hostMemory(l node.Layout, n node.Node) (map[string]string, error) {
	mounts, err := readMountinfo(l, "/proc/self/mountinfo")
	if err != nil {
		return nil, err
	}
	out := map[string]string{}
	for _, m := range mounts {
		if m.Type == "tmpfs" || m.Type == "ramfs" {
			if _, seen := out[m.Device]; !seen {
				out[m.Device] = m.Target
			}
		}
	}
	for _, m := range slices.Concat(n.Shm, n.Tmpfs) {
		delete(out, m.Device)
	}
	return out, nil
}

func mountReason(m node.Mount, host map[string]string) string {
	folder, inMemory := host[m.Device]
	switch {
	case remote(m.Type):
		return "it mounts a " + m.Type + " volume at " + m.Target
	case strings.HasPrefix(m.Source, "/dev/rbd"):
		return "it mounts the network disk " + m.Source + " at " + m.Target
	case strings.HasSuffix(m.Source, "//deleted") || strings.HasSuffix(m.Root, "//deleted"):
		return "it mounts a deleted file at " + m.Target + ", which cannot be mounted again"
	case inMemory:
		return "it mounts " + filepath.Join(folder, m.Root) + " of the machine at " + m.Target + ", which is only in memory and would be gone"
	}
	return ""
}

// movedVolumes finds volumes in another folder than the usual one of the kubelet. Nothing below it
// is saved, and an empty folder would be mounted in place of each.
func movedVolumes(p node.Pod, c node.Container) ([]string, error) {
	file := filepath.Join(c.Bundle, "config.json")
	data, err := os.ReadFile(file)
	if err != nil {
		return nil, err
	}
	var config struct{ Mounts []struct{ Source string } }
	if err := json.Unmarshal(data, &config); err != nil {
		return nil, fmt.Errorf("%s: %w", file, err)
	}
	var out []string
	for _, m := range config.Mounts {
		if strings.Contains(m.Source, "/pods/"+p.UID+"/") && !strings.HasPrefix(m.Source, kubeletPods) {
			out = append(out, "its volume "+m.Source+" is not below "+kubeletPods+", where volumes are looked for")
		}
	}
	return out, nil
}

// remote reports whether a file system is served over a network or by a program.
func remote(kind string) bool {
	return slices.Contains([]string{"nfs", "nfs4", "cifs", "smb3", "ceph", "9p", "fuse", "fuseblk"}, kind) ||
		strings.HasPrefix(kind, "fuse.")
}
