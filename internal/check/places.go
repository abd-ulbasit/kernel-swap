package check

import (
	"context"
	"fmt"
	"path"
	"path/filepath"
	"slices"
	"strings"

	"github.com/abd-ulbasit/kernel-swap/internal/node"
)

// realPath follows links as the mount of a container did. A path that is gone stays as it is.
func realPath(l node.Layout, file string) string {
	root, err := filepath.EvalSymlinks(l.Path("/"))
	if err != nil {
		return file
	}
	real, err := filepath.EvalSymlinks(l.Path(file))
	if err != nil {
		return file
	}
	return path.Join("/", strings.TrimPrefix(real, root))
}

// inside reports whether file is dir or something in it.
func inside(file, dir string) bool {
	return file == dir || strings.HasPrefix(file, strings.TrimSuffix(dir, "/")+"/")
}

// under is the mount of the machine that a path lies on. Of two at one place the later one is on top.
func (h *hostMounts) under(file string) node.Mount {
	var out node.Mount
	for _, m := range h.all {
		if inside(file, m.Target) && len(m.Target) >= len(out.Target) {
			out = m
		}
	}
	return out
}

// origin is where a path really is, if the kubelet bound a folder there for a subPath. The plan makes
// such a bind again from its source.
func (h *hostMounts) origin(file string) string {
	on := h.under(file).Target
	source, bound := h.binds[on]
	if !bound {
		return file
	}
	return path.Join(source, strings.TrimPrefix(file, on))
}

// diskBack reports whether a part of a disk is there again, at the same place and before the pods need
// it. What counts is the place and not the disk: a second mount of the disk that "/" is on may have
// been made by hand. from is the path that the container's mount came from, "" if nobody knows.
func (h *hostMounts) diskBack(ctx context.Context, m node.Mount, from string) (bool, error) {
	if from != "" {
		on := h.under(h.origin(from))
		// Something else was mounted there since. The container would find that after the jump.
		if on.Device != m.Device || !inside(m.Root, on.Root) {
			return false, nil
		}
		return h.atBoot(ctx, on.Target)
	}
	found := false
	for _, on := range h.all {
		if _, bound := h.binds[on.Target]; bound || on.Device != m.Device || !inside(m.Root, on.Root) {
			continue
		}
		if back, err := h.atBoot(ctx, on.Target); !back || err != nil {
			return false, err
		}
		found = true
	}
	return found, nil
}

// atBoot reports whether the machine makes the mount at target again by itself and in time: "/", or a
// place for which systemd says so.
func (h *hostMounts) atBoot(ctx context.Context, target string) (bool, error) {
	if target == "/" {
		return true, nil
	}
	if strings.HasPrefix(target, "/var/lib/kubelet/") || strings.HasPrefix(target, "/run/") {
		return false, nil
	}
	if back, known := h.boot[target]; known {
		return back, nil
	}
	unit, err := h.r.Run(ctx, nil, "systemctl", "show", "--property=Before,WantedBy,RequiredBy", "--", target)
	if err != nil {
		return false, fmt.Errorf("ask systemd whether %s is mounted at boot: %w", target, err)
	}
	h.boot[target] = mountedInTime(string(unit))
	return h.boot[target], nil
}

// bootTargets are what systemd starts at every boot. Mounts that only these want are made again.
var bootTargets = []string{"local-fs.target", "sysinit.target", "basic.target", "multi-user.target", "graphical.target"}

// mountedInTime reads what systemd says about a mount. A mount made by hand has nobody that wants it
// at boot, and "noauto" in fstab or a unit that is not enabled is the same. With "nofail" in fstab
// nothing waits for it, so the pods may come first. Our own unit comes after local-fs.target.
func mountedInTime(unit string) bool {
	wanted, before := false, false
	for line := range strings.Lines(unit) {
		name, value, _ := strings.Cut(strings.TrimSpace(line), "=")
		units := strings.Fields(value)
		switch name {
		case "WantedBy", "RequiredBy":
			wanted = wanted || slices.ContainsFunc(units, func(u string) bool { return slices.Contains(bootTargets, u) })
		case "Before":
			before = slices.Contains(units, "local-fs.target")
		}
	}
	return wanted && before
}
