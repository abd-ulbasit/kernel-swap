package check

import (
	"context"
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
func volumeReasons(ctx context.Context, h *hostMounts, l node.Layout, n node.Node, p node.Pod, c node.Container) ([]string, error) {
	var out []string
	// Only those of the overlay snapshotter are known here. One of another kind would just be missing.
	rootfs := n.HasRootfs(c.ID)
	if !rootfs {
		out = append(out, "its root file system is not an overlay in k3s's own folder, and would not be mounted again")
	}
	mounts, err := readMountinfo(l, fmt.Sprintf("/proc/%d/mountinfo", c.Pid))
	if err != nil {
		return nil, err
	}
	config, err := configMounts(c)
	if err != nil {
		return nil, err
	}
	for _, m := range mounts {
		if m.Target == "/" && !rootfs {
			continue // said above
		}
		from := machinePath(config, m.Target)
		if from != "" {
			from = realPath(l, from)
		}
		why, err := h.reason(ctx, m, from)
		if err != nil {
			return nil, err
		}
		// A file system can be mounted with several roots at one place. Say it once.
		if why != "" && !slices.Contains(out, why) {
			out = append(out, why)
		}
	}
	return append(out, movedVolumes(p, config)...), nil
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

// movedVolumes finds volumes in another folder than the usual one of the kubelet. Nothing below it
// is saved, and an empty folder would be mounted in place of each.
func movedVolumes(p node.Pod, mounts []configMount) []string {
	var out []string
	for _, m := range mounts {
		if strings.Contains(m.Source, "/pods/"+p.UID+"/") && !strings.HasPrefix(m.Source, kubeletPods) {
			out = append(out, "its volume "+m.Source+" is not below "+kubeletPods+", where volumes are looked for")
		}
	}
	return out
}

type configMount struct{ Destination, Source string }

// configMounts lists what the container's config.json says is mounted into it.
func configMounts(c node.Container) ([]configMount, error) {
	file := filepath.Join(c.Bundle, "config.json")
	data, err := os.ReadFile(file)
	if err != nil {
		return nil, err
	}
	var config struct{ Mounts []configMount }
	if err := json.Unmarshal(data, &config); err != nil {
		return nil, fmt.Errorf("%s: %w", file, err)
	}
	return config.Mounts, nil
}

// remote reports whether a file system is served over a network or by a program.
func remote(kind string) bool {
	return slices.Contains([]string{"nfs", "nfs4", "cifs", "smb3", "ceph", "9p", "fuse", "fuseblk"}, kind) ||
		strings.HasPrefix(kind, "fuse.")
}
