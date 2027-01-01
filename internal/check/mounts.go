package check

import (
	"context"
	"fmt"
	"path/filepath"
	"slices"
	"strings"

	"github.com/abd-ulbasit/kernel-swap/internal/node"
	"github.com/abd-ulbasit/kernel-swap/internal/run"
)

// hostMounts is what is known of the machine's file systems, to judge the mounts of containers.
// Devices are numbers like "0:53".
type hostMounts struct {
	r run.Runner
	// memory: the machine's own file systems in memory, number to folder.
	memory map[string]string
	// planned: the file systems of the pods that the plan makes again.
	planned map[string]bool
	// disks: where each file system of the machine is mounted. boot: what is known to come back.
	disks map[string][]string
	boot  map[string]bool
}

func readHostMounts(r run.Runner, l node.Layout, n node.Node) (*hostMounts, error) {
	mounts, err := readMountinfo(l, "/proc/self/mountinfo")
	if err != nil {
		return nil, err
	}
	h := &hostMounts{r: r, memory: map[string]string{}, planned: map[string]bool{},
		disks: map[string][]string{}, boot: map[string]bool{}}
	for _, m := range mounts {
		h.disks[m.Device] = append(h.disks[m.Device], m.Target)
		if m.Target == "/" {
			h.boot[m.Device] = true
		}
		if m.Type == "tmpfs" || m.Type == "ramfs" {
			if _, seen := h.memory[m.Device]; !seen {
				h.memory[m.Device] = m.Target
			}
		}
	}
	// Those of the pods are saved and made again. What else is in memory, such as a folder in /run,
	// is gone after the jump.
	for _, m := range slices.Concat(n.Overlays, n.Shm, n.Tmpfs) {
		h.planned[m.Device] = true
		delete(h.memory, m.Device)
	}
	return h, nil
}

// reason says why a mount of a container would not be there again, or "" if it would. Only what is
// known to come back passes: a kind that nobody thought of must not.
func (h *hostMounts) reason(ctx context.Context, m node.Mount) (string, error) {
	folder, inMemory := h.memory[m.Device]
	switch {
	case remote(m.Type):
		return "it mounts a " + m.Type + " volume at " + m.Target, nil
	case strings.HasPrefix(m.Source, "/dev/rbd"):
		return "it mounts the network disk " + m.Source + " at " + m.Target, nil
	case strings.HasSuffix(m.Source, "//deleted") || strings.HasSuffix(m.Root, "//deleted"):
		return "it mounts a deleted file at " + m.Target + ", which cannot be mounted again", nil
	case inMemory:
		return "it mounts " + filepath.Join(folder, m.Root) + " of the machine at " + m.Target + ", which is only in memory and would be gone", nil
	}
	back, err := h.comesBack(ctx, m)
	if back || err != nil {
		return "", err
	}
	article := "a "
	if strings.ContainsAny(m.Type[:min(1, len(m.Type))], "aeio") {
		article = "an "
	}
	return "it mounts " + article + m.Type + " at " + m.Target + ", which would not be there again", nil
}

func (h *hostMounts) comesBack(ctx context.Context, m node.Mount) (bool, error) {
	switch m.Type {
	// The kernel makes these itself, and they hold nothing of their own.
	case "proc", "sysfs", "cgroup2", "mqueue", "devpts", "devtmpfs":
		return true, nil
	case "overlay":
		return h.planned[m.Device], nil
	// Not one of the machine's (those were refused before): the container's own, which CRIU saves.
	case "tmpfs":
		return true, nil
	case "ext2", "ext3", "ext4", "xfs", "btrfs", "f2fs", "vfat", "exfat":
		return h.atBoot(ctx, m.Device)
	}
	return false, nil
}

// atBoot reports whether the machine mounts this disk again by itself: at "/", or at a place for
// which systemd has a unit file. A mount made by hand or by the kubelet has none.
func (h *hostMounts) atBoot(ctx context.Context, device string) (bool, error) {
	if back, known := h.boot[device]; known {
		return back, nil
	}
	for _, target := range h.disks[device] {
		if strings.HasPrefix(target, "/var/lib/kubelet/") || strings.HasPrefix(target, "/run/") {
			continue
		}
		unit, err := h.r.Run(ctx, nil, "systemctl", "show", "--property=FragmentPath", "--value", "--", target)
		if err != nil {
			return false, fmt.Errorf("ask systemd whether %s is mounted at boot: %w", target, err)
		}
		if strings.TrimSpace(string(unit)) != "" {
			h.boot[device] = true
			return true, nil
		}
	}
	h.boot[device] = false
	return false, nil
}
