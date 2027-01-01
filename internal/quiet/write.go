package quiet

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"syscall"
	"time"

	"github.com/abd-ulbasit/kernel-swap/internal/node"
)

// errorMark holds the write error that stopped a swap. It is in /run, so it ends with this kernel. It is
// there from the first write on and goes when all went well: kill -9 can come at any moment, and then
// nobody would write down what the disks said, or that they said nothing.
const errorMark = "/run/kernel-swap/write-error"

// unheard is what it says meanwhile.
const unheard = "the program was ended while it wrote to the disks, so nobody heard what they said"

const writing = "write everything to the disks"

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

// writeMost begins the first write, and waits only a little for it.
func (m *maker) writeMost() error {
	if old := Unwritten(m.root); old != "" {
		return errors.New("an earlier swap met a disk that failed: " + old)
	}
	if err := m.note(unheard); err != nil {
		return err
	}
	m.undo = append(m.undo, m.gather)
	m.first = m.start(writing, m.write)
	select {
	case <-m.first.done:
		return m.end(m.first)
	case <-time.After(headStart):
		return nil // once all others are frozen, it comes to an end
	}
}

// endMost waits for the first write. What it says counts: the kernel tells an error only once, so the
// second write would know nothing of it.
func (m *maker) endMost() error { return m.end(m.first) }

// writeRest writes what came since, now that nobody adds to it.
func (m *maker) writeRest() error { return m.end(m.start(writing, m.write)) }

// write writes out every file system on a disk, one by one. "sync" without a name does all of them at
// once, but never says that a write failed.
func (m *maker) write(ctx context.Context, j *job) error {
	mounts, err := m.mounts()
	if err != nil {
		return err
	}
	done := map[string]bool{} // many mounts share one file system
	lost := map[string]error{}
	for _, mount := range mounts {
		if done[mount.Device] || !onDisk(mount) {
			continue
		}
		if err := m.leadsTo(mount); err != nil {
			lost[mount.Device] = err
			continue
		}
		done[mount.Device] = true
		j.waitsFor(m.disk(mount))
		// A cancel waits for it: a sync that is killed may take the only word of an error with it.
		if _, err := m.r.Run(context.WithoutCancel(ctx), nil, "sync", "-f", mount.Target); err != nil {
			err = fmt.Errorf("write everything on %s to the disk: %w", mount.Target, err)
			return errors.Join(err, m.remember(err))
		}
	}
	for device, err := range lost {
		if !done[device] {
			return err
		}
	}
	return nil
}

// leadsTo says whether the folder of a mount still leads to its file system. If another one was mounted
// over it, "sync -f" would write out that one, and nobody would know.
func (m *maker) leadsTo(mount node.Mount) error {
	device, err := deviceAt(m.root, mount.Target)
	if err == nil && device != mount.Device {
		err = fmt.Errorf("file system %s is hidden below %s", mount.Device, device)
	}
	if err != nil {
		return fmt.Errorf("write everything on %s to the disk: %w", mount.Target, err)
	}
	return nil
}

// deviceAt gives the number of the file system at a folder, as in mountinfo. The one that stat gives is
// another one on btrfs. Tests replace it.
var deviceAt = func(root, folder string) (string, error) {
	f, err := os.OpenFile(filepath.Join(root, folder), os.O_RDONLY|syscall.O_NONBLOCK, 0)
	if err != nil {
		return "", err
	}
	defer f.Close()
	info, err := os.ReadFile(filepath.Join(root, "/proc/self/fdinfo", strconv.Itoa(int(f.Fd()))))
	if err != nil {
		return "", err
	}
	mounts, err := os.ReadFile(filepath.Join(root, "/proc/self/mountinfo"))
	if err != nil {
		return "", err
	}
	return deviceOf(string(info), string(mounts))
}

// deviceOf finds the mount of an open file, and the file system of that mount.
func deviceOf(fdinfo, mountinfo string) (string, error) {
	for line := range strings.Lines(fdinfo) {
		id, ok := strings.CutPrefix(line, "mnt_id:")
		if !ok {
			continue
		}
		for mount := range strings.Lines(mountinfo) {
			if f := strings.Fields(mount); len(f) > 2 && f[0] == strings.TrimSpace(id) {
				return f[2], nil
			}
		}
	}
	return "", fmt.Errorf("no mount for an open file that says %q", fdinfo)
}

func (m *maker) remember(err error) error {
	m.lost.Store(true)
	return m.note(err.Error())
}

// forget is for when every disk said that it took everything.
func (m *maker) forget() error {
	err := os.Remove(m.path(errorMark))
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	return err
}

func (m *maker) note(words string) error {
	file := m.path(errorMark)
	if err := os.MkdirAll(filepath.Dir(file), 0o700); err != nil {
		return err
	}
	return os.WriteFile(file, []byte(words), 0o600)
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
