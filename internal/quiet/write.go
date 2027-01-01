package quiet

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/abd-ulbasit/kernel-swap/internal/node"
)

// errorMark holds the write error that stopped a swap. It is in /run, so it ends with this kernel.
const errorMark = "/run/kernel-swap/write-error"

// headStart is how long everything else goes on while the first write is under way. The pods stand
// still meanwhile, and a program that writes without end would make that as long as it likes.
var headStart = 5 * time.Second

// Unwritten is what an earlier call of Make could not write to a disk, "" if nothing. The kernel tells an
// error only once, and a program that has not asked yet would never hear of it after a jump.
func Unwritten(root string) string {
	data, err := os.ReadFile(filepath.Join(root, errorMark))
	if errors.Is(err, os.ErrNotExist) {
		return ""
	}
	if err != nil {
		return err.Error()
	}
	return strings.TrimSpace(string(data))
}

func (m *maker) writeMost() error {
	done := make(chan error, 1)
	go func() { done <- m.write() }()
	select {
	case err := <-done:
		return err
	case <-time.After(headStart):
		return nil // once all others are frozen, it comes to an end
	}
}

// write writes out every file system on a disk, one by one. "sync" without a name does all of them at
// once, but never says that a write failed.
func (m *maker) write() error {
	mounts, err := m.mounts()
	if err != nil {
		return err
	}
	done := map[string]bool{} // many mounts share one file system
	for _, mount := range mounts {
		if done[mount.Device] || !onDisk(mount) {
			continue
		}
		done[mount.Device] = true
		if _, err := m.r.Run(m.ctx, nil, "sync", "-f", mount.Target); err != nil {
			err = fmt.Errorf("write everything on %s to the disk: %w", mount.Target, err)
			if m.ctx.Err() == nil {
				err = errors.Join(err, m.remember(err))
			}
			return err
		}
	}
	return nil
}

func (m *maker) remember(err error) error {
	file := m.path(errorMark)
	if err := os.MkdirAll(filepath.Dir(file), 0o700); err != nil {
		return err
	}
	return os.WriteFile(file, []byte(err.Error()), 0o600)
}

// onDisk: a file system that is written to a disk of this machine. One that a program serves would
// wait for that program, which may be frozen.
func onDisk(m node.Mount) bool {
	return !slices.Contains(strings.Split(m.Options, ","), "ro") && !strings.HasPrefix(m.Type, "fuse") &&
		(strings.HasPrefix(m.Source, "/dev/") || m.Type == "zfs")
}

func (m *maker) mounts() ([]node.Mount, error) {
	data, err := os.ReadFile(m.path("/proc/self/mountinfo"))
	if err != nil {
		return nil, err
	}
	return node.ParseMountinfo(data)
}
