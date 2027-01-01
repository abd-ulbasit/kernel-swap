package check

import (
	"context"
	"path/filepath"
	"slices"
	"strings"

	"github.com/abd-ulbasit/kernel-swap/internal/node"
	"github.com/abd-ulbasit/kernel-swap/internal/run"
	"github.com/abd-ulbasit/kernel-swap/internal/save"
)

// hostMounts is what is known of the machine's file systems, to judge the mounts of containers.
// Devices are numbers like "0:53".
type hostMounts struct {
	r run.Runner
	// memory: the machine's own file systems in memory, number to folder.
	memory map[string]string
	// planned: the file systems of the pods that the plan makes again.
	planned map[string]bool
	// all: every mount of the machine, in order. binds: what the kubelet bound, place to source.
	all   []node.Mount
	binds map[string]string
	// boot: whether the machine makes the mount at this place again at boot, as far as it was asked.
	boot map[string]bool
}

func readHostMounts(r run.Runner, l node.Layout, n node.Node) (*hostMounts, error) {
	mounts, err := readMountinfo(l, "/proc/self/mountinfo")
	if err != nil {
		return nil, err
	}
	h := &hostMounts{r: r, memory: map[string]string{}, planned: map[string]bool{},
		all: mounts, binds: map[string]string{}, boot: map[string]bool{}}
	// Machine tells of a bind without a known source. Here it is then a mount that does not come back.
	for _, b := range n.Binds {
		if source, err := save.BindSource(l, n, b.Target); err == nil {
			h.binds[b.Target] = source
		}
	}
	for _, m := range mounts {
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
// known to come back passes: a kind that nobody thought of must not. from is as in diskBack.
func (h *hostMounts) reason(ctx context.Context, m node.Mount, from string) (string, error) {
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
	back, err := h.comesBack(ctx, m, from)
	if back || err != nil {
		return "", err
	}
	article := "a "
	if strings.ContainsAny(m.Type[:min(1, len(m.Type))], "aeio") {
		article = "an "
	}
	return "it mounts " + article + m.Type + " at " + m.Target + ", which would not be there again", nil
}

func (h *hostMounts) comesBack(ctx context.Context, m node.Mount, from string) (bool, error) {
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
		return h.diskBack(ctx, m, from)
	}
	return false, nil
}
