package facts

import (
	"errors"
	"fmt"
	"hash/crc32"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"syscall"

	"github.com/abd-ulbasit/kernel-swap/internal/node"
)

// CgroupFiles are the settings that are compared. What is here must come back: see save.CgroupValues.
var CgroupFiles = []string{
	"cpu.weight", "cpu.max", "cpu.idle", "memory.max", "memory.high", "memory.low",
	"memory.min", "memory.swap.max", "memory.oom.group", "pids.max", "cpuset.cpus", "cpuset.mems",
	"cgroup.freeze",
}

var castagnoli = crc32.MakeTable(crc32.Castagnoli)

// levels splits a container's cgroup into the groups that are its pod's own (the container's scope
// and the pod's slice) and those above, which pods share.
func levels(cgroup string) (own, shared []string, err error) {
	parts := strings.Split(cgroup, "/")
	if parts[0] != "kubepods.slice" || len(parts) < 3 || slices.Contains(parts, "..") {
		return nil, nil, fmt.Errorf("cgroup %q is not a container below kubepods.slice", cgroup)
	}
	for i := len(parts); i > 0; i-- {
		level := strings.Join(parts[:i], "/")
		if i >= len(parts)-1 {
			own = append(own, level)
		} else {
			shared = append(shared, level)
		}
	}
	return own, shared, nil
}

// podCgroups reads the pod's slice and each container's scope, each once.
func (t taker) podCgroups(out Facts, prefix string, containers []node.Container) error {
	var all []string
	for _, c := range containers {
		if c.Ended { // its group went with it, and the pod's own is that of the sandbox too
			continue
		}
		own, _, err := levels(c.Cgroup)
		if err != nil {
			return err
		}
		all = append(all, own...)
	}
	slices.Sort(all)
	for _, level := range slices.Compact(all) {
		if err := t.cgroup(out, prefix+"cgroup/", level); err != nil {
			return err
		}
	}
	return nil
}

// sharedCgroups reads each shared level once, however many pods are below it.
func (t taker) sharedCgroups(out Facts) error {
	done := map[string]bool{}
	for _, p := range t.n.Pods {
		for _, c := range p.Containers {
			if c.Ended {
				continue
			}
			_, shared, err := levels(c.Cgroup)
			if err != nil {
				return err
			}
			for _, level := range shared {
				if done[level] {
					continue
				}
				done[level] = true
				if err := t.cgroup(out, "host/cgroup/", level); err != nil {
					return err
				}
			}
		}
	}
	return nil
}

// cgroup adds the settings of one group. A file the kernel does not offer gives no line, and Compare
// reports a line that was there before. A group that is not there is an error.
func (t taker) cgroup(out Facts, prefix, level string) error {
	dir := t.l.Path("/sys/fs/cgroup/" + level)
	if _, err := os.Stat(dir); err != nil {
		return err
	}
	for _, name := range CgroupFiles {
		data, err := os.ReadFile(filepath.Join(dir, name))
		if errors.Is(err, fs.ErrNotExist) {
			continue
		}
		if err != nil {
			return err
		}
		if err := add(out, prefix+level+"/"+name, strings.TrimSpace(string(data))); err != nil {
			return err
		}
	}
	return nil
}

// sum is the owner, size and CRC-32C of a file, or where a link points. Other things are named by kind.
//
// Why so careful: the pod runs and owns the folder. Between the listing and the opening it can put
// a pipe there, which would hang us with all traffic blocked, or a link to a file of the host.
func sum(root *os.Root, name string, mode fs.FileMode) (string, error) {
	if mode&fs.ModeSymlink != 0 {
		target, err := root.Readlink(name)
		return "link to " + target, err
	}
	if !mode.IsRegular() {
		return "not a file: " + mode.Type().String(), nil
	}
	f, err := root.OpenFile(name, os.O_RDONLY|syscall.O_NONBLOCK, 0)
	if err != nil {
		return "", err
	}
	defer f.Close()
	info, err := f.Stat()
	if err != nil {
		return "", err
	}
	if !info.Mode().IsRegular() {
		return "not a file: " + info.Mode().Type().String(), nil
	}
	h := crc32.New(castagnoli)
	size, err := io.Copy(h, f)
	if err != nil {
		return "", fmt.Errorf("read %s: %w", name, err)
	}
	return fmt.Sprintf("size=%d crc=%08x %s", size, h.Sum32(), rights(info)), nil
}

func rights(info fs.FileInfo) string {
	owner := "?"
	if s, ok := info.Sys().(*syscall.Stat_t); ok {
		owner = fmt.Sprintf("%d:%d", s.Uid, s.Gid)
	}
	return "mode=" + info.Mode().String() + " owner=" + owner
}
