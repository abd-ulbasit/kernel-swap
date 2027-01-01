package save

import (
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"syscall"

	"github.com/abd-ulbasit/kernel-swap/internal/node"
)

// spare is what the way back may write to a disk apart from deleted files: the records of containerd and
// runc, logs and the marks of the plan. It is far more than they were ever seen to need.
const spare = 256 << 20

// freeBytes is how much can still be written at a path. Tests replace it.
var freeBytes = func(path string) (uint64, error) {
	var s syscall.Statfs_t
	if err := syscall.Statfs(path, &s); err != nil {
		return 0, err
	}
	return uint64(s.Bavail) * uint64(s.Bsize), nil
}

// Room says whether the disks have room for the way back. CRIU writes the files that were deleted and are
// still open to their disk again. If that fails after the jump, all pods start anew. Before it, they just
// go on. So this is the last thing to look at before the jump.
func Room(l node.Layout, n node.Node, dir string) error {
	deleted, err := deletedFiles(filepath.Join(dir, "images"))
	if err != nil {
		return fmt.Errorf("add up the deleted files: %w", err)
	}
	return room(l, n, dir, deleted)
}

// RoomAtAll asks for what is known before the pods are paused. How much the deleted files need is known only
// when they are saved.
func RoomAtAll(l node.Layout, n node.Node, dir string) error { return room(l, n, dir, 0) }

func room(l node.Layout, n node.Node, dir string, deleted uint64) error {
	d, err := written(l, n, dir)
	if err != nil {
		return fmt.Errorf("find the disks that are written to: %w", err)
	}
	for i, folder := range d.folders {
		need := deleted
		if i < d.ours {
			need += spare
		}
		free, err := freeBytes(l.Path(folder))
		if err != nil {
			return fmt.Errorf("ask for the free room in %s: %w", folder, err)
		}
		if free < need {
			return fmt.Errorf("the disk of %s has %d MB free, and the way back needs %d MB", folder, free>>20, need>>20)
		}
	}
	return nil
}

// disks collects one folder for each disk.
type disks struct {
	all     []node.Mount
	folders []string
	ours    int // the way back itself writes to so many of them, the first ones
	seen    map[string]bool
}

// written lists a folder on every disk that the way back or a pod can write to. To the disks of the pods
// the way back writes only deleted files. They can be small, such as the one for the firmware.
func written(l node.Layout, n node.Node, dir string) (*disks, error) {
	data, err := os.ReadFile(l.Path("/proc/self/mountinfo"))
	if err != nil {
		return nil, err
	}
	all, err := node.ParseMountinfo(data)
	if err != nil {
		return nil, err
	}
	own, err := filepath.Rel(l.Path("/"), dir)
	if err != nil {
		return nil, err
	}
	d := &disks{all: all, seen: map[string]bool{}}
	places := []string{"/" + own, "/var/lib/kubelet/pods"}
	for _, m := range n.Overlays {
		for _, o := range strings.Split(m.Options, ",") {
			if upper, ok := strings.CutPrefix(o, "upperdir="); ok {
				places = append(places, upper)
			}
		}
	}
	for _, place := range places {
		d.add(node.Under(all, node.RealPath(l, place)))
	}
	d.ours = len(d.folders)
	for _, p := range n.Pods {
		for _, c := range p.Containers {
			if err := d.volumes(l, c); err != nil {
				return nil, err
			}
		}
	}
	return d, nil
}

// volumes adds the disks of a container's volumes. What the kubelet mounted does not say enough: a hostPath
// is not there, and a volume that the container only reads is writable there.
func (d *disks) volumes(l node.Layout, c node.Container) error {
	mounts, err := node.ConfigMounts(c)
	if err != nil {
		return err
	}
	for _, m := range mounts {
		if m.ReadOnly() {
			continue
		}
		source := node.RealPath(l, m.Source)
		on := node.Under(d.all, source)
		for _, m := range d.all { // a hostPath brings along what is mounted in it
			if (m == on || node.Inside(m.Target, source)) && canFill(m) {
				d.add(m)
			}
		}
	}
	return nil
}

// canFill leaves out file systems in memory, which are made again, and a CD, which is always full.
func canFill(m node.Mount) bool {
	return (strings.HasPrefix(m.Source, "/dev/") || m.Type == "zfs") && !slices.Contains(strings.Split(m.Options, ","), "ro")
}

// add notes the mount's own folder, because a folder in it may be gone.
func (d *disks) add(m node.Mount) {
	if !d.seen[m.Device] {
		d.seen[m.Device] = true
		d.folders = append(d.folders, m.Target)
	}
}

// deletedFiles adds up what CRIU saved of files that are in no folder any more.
func deletedFiles(images string) (sum uint64, err error) {
	err = filepath.WalkDir(images, func(_ string, d fs.DirEntry, err error) error {
		if err != nil || !strings.HasPrefix(d.Name(), "ghost-file-") {
			return err
		}
		info, err := d.Info()
		if err == nil {
			sum += uint64(info.Size())
		}
		return err
	})
	return sum, err
}
