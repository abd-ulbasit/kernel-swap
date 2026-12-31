package node

import (
	"fmt"
	"os"
	"path"
	"strings"
)

// readMounts sorts the node's own mounts into the four kinds a restore has to build again.
func readMounts(l Layout, n *Node) error {
	file := l.Path("/proc/self/mountinfo")
	data, err := os.ReadFile(file)
	if err != nil {
		return err
	}
	mounts, err := ParseMountinfo(data)
	if err != nil {
		return fmt.Errorf("%s: %w", file, err)
	}
	for _, m := range mounts {
		switch {
		case m.Type == "overlay" && below(m.Target, tasksDir):
			n.Overlays = append(n.Overlays, m)
		case m.Type == "tmpfs" && isShm(m.Target):
			n.Shm = append(n.Shm, m)
		// A part of a tmpfs (a subPath) is a bind: a new tmpfs there would be empty.
		case m.Type == "tmpfs" && m.Root == "/" && below(m.Target, kubeletPods):
			n.Tmpfs = append(n.Tmpfs, m)
		case below(m.Target, kubeletPods):
			n.Binds = append(n.Binds, m)
		}
	}
	return nil
}

func below(target, dir string) bool { return strings.HasPrefix(target, dir+"/") }

// isShm reports whether target is <sandboxes>/<id>/shm.
func isShm(target string) bool {
	return path.Base(target) == "shm" && path.Dir(path.Dir(target)) == sandboxesDir
}
