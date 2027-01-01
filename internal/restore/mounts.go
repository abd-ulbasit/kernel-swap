package restore

import (
	"bytes"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/abd-ulbasit/kernel-swap/internal/node"
	"github.com/abd-ulbasit/kernel-swap/internal/save"
)

// unpack makes the folder and fills it from one archive.
func (x restorer) unpack(folder, archive string) error {
	if err := os.MkdirAll(x.l.Path(folder), 0o711); err != nil {
		return err
	}
	return x.command("tar", append([]string{"-C", x.l.Path(folder), "-xpf", x.image(archive)}, save.TarKeep...)...)
}

// fill unpacks into a new file system in memory, and counts. Now is the time: as soon as the pod runs
// again nobody can tell files that it deleted from files that never came back.
func (x restorer) fill(folder, archive string) error {
	names, err := x.r.Run(x.ctx, nil, "tar", append([]string{"-C", x.l.Path(folder), "-xpvf", x.image(archive)}, save.TarKeep...)...)
	if err != nil {
		return err
	}
	found := 0
	err = filepath.WalkDir(x.l.Path(folder), func(_ string, _ fs.DirEntry, err error) error {
		found++
		return err
	})
	if want := bytes.Count(names, []byte("\n")); err == nil && found != want {
		err = fmt.Errorf("%s holds %d files and folders, and %s has %d", folder, found, archive, want)
	}
	return err
}

func (x restorer) containerdFolder() error {
	if err := x.unpack(save.Containerd, save.RunTar); err != nil {
		return err
	}
	// Sockets of the old boot would keep the new programs from listening.
	for _, pattern := range []string{"*.sock", "*.ttrpc"} {
		old, err := filepath.Glob(filepath.Join(x.l.Path(save.Containerd), pattern))
		if err != nil {
			return err
		}
		for _, socket := range old {
			if err := os.Remove(socket); err != nil {
				return err
			}
		}
	}
	return nil
}

func (x restorer) flannel() error { return x.unpack(save.Flannel, save.FlannelTar) }

// options drops those that a mount of the new kernel does not take.
func options(saved string) []string {
	kept := slices.DeleteFunc(strings.Split(saved, ","), func(o string) bool {
		return o == "seclabel" || o == "inode64" || o == "rw" || o == ""
	})
	if len(kept) == 0 {
		return nil
	}
	return []string{"-o", strings.Join(kept, ",")}
}

func (x restorer) mount(m node.Mount, chdir bool) error {
	if err := os.MkdirAll(x.l.Path(m.Target), 0o711); err != nil {
		return err
	}
	args := append([]string{"-t", m.Type}, options(m.Options)...)
	args = append(args, m.Source, x.l.Path(m.Target))
	if !chdir {
		return x.command("mount", args...)
	}
	return x.command("env", append([]string{"--chdir=" + x.l.Path(snapshots), "mount"}, args...)...)
}

// containerMounts makes the containers' file systems and the pods' shared memory.
func (x restorer) containerMounts() error {
	for _, m := range x.n.Overlays {
		if err := x.mount(m, true); err != nil {
			return err
		}
	}
	for i, m := range x.n.Shm {
		if err := x.mount(m, false); err != nil {
			return err
		}
		if err := x.fill(m.Target, save.ShmTar(i)); err != nil {
			return err
		}
	}
	return nil
}

func (x restorer) tmpfs() error {
	for i, m := range x.n.Tmpfs {
		if err := x.mount(m, false); err != nil {
			return err
		}
		if err := x.fill(m.Target, save.TmpfsTar(i)); err != nil {
			return err
		}
	}
	return nil
}

func (x restorer) binds() error {
	var binds []save.Bind
	if err := x.readJSON(save.BindFile, &binds); err != nil {
		return err
	}
	for _, b := range binds {
		source, target := x.l.Path(b.Source), x.l.Path(b.Target)
		if err := mountPoint(target, b.Dir); err != nil {
			return err
		}
		if err := x.command("mount", "--bind", source, target); err != nil {
			return err
		}
		if !b.ReadOnly {
			continue
		}
		if err := x.command("mount", "-o", "remount,bind,ro", target); err != nil {
			return err
		}
	}
	return nil
}

// mountPoint makes the folder, or the empty file, to mount on.
func mountPoint(target string, dir bool) error {
	if dir {
		return os.MkdirAll(target, 0o755)
	}
	if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
		return err
	}
	f, err := os.OpenFile(target, os.O_CREATE|os.O_EXCL, 0o644)
	if errors.Is(err, fs.ErrExist) {
		return nil
	}
	if err != nil {
		return err
	}
	return f.Close()
}
