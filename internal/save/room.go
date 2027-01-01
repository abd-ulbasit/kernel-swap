package save

import (
	"fmt"
	"io/fs"
	"path/filepath"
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
	need, err := deletedFiles(filepath.Join(dir, "images"))
	if err != nil {
		return fmt.Errorf("add up the deleted files: %w", err)
	}
	need += spare
	for _, folder := range written(l, n, dir) {
		free, err := freeBytes(folder)
		if err != nil {
			return fmt.Errorf("ask for the free room in %s: %w", folder, err)
		}
		if free < need {
			return fmt.Errorf("the disk of %s has %d MB free, and the way back needs %d MB", folder, free>>20, need>>20)
		}
	}
	return nil
}

// written lists folders on every disk that pods write to: their volumes and the top layers of containers.
func written(l node.Layout, n node.Node, dir string) []string {
	folders := []string{dir, l.KubeletPods()}
	for _, m := range n.Overlays {
		for _, o := range strings.Split(m.Options, ",") {
			if upper, ok := strings.CutPrefix(o, "upperdir="); ok {
				folders = append(folders, l.Path(upper))
			}
		}
	}
	for _, m := range n.Binds {
		if strings.HasPrefix(m.Source, "/dev/") {
			folders = append(folders, l.Path(m.Target))
		}
	}
	return folders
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
