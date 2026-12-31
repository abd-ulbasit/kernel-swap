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
)

var cgroupFiles = []string{
	"cpu.weight", "cpu.max", "cpu.idle", "memory.max", "memory.high", "memory.low",
	"memory.min", "memory.swap.max", "pids.max", "cpuset.cpus", "cpuset.mems",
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

func (t taker) podCgroups(out Facts, prefix, cgroup string) error {
	own, _, err := levels(cgroup)
	if err != nil {
		return err
	}
	for _, level := range own {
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
	for _, name := range cgroupFiles {
		data, err := os.ReadFile(filepath.Join(dir, name))
		if errors.Is(err, fs.ErrNotExist) {
			continue
		}
		if err != nil {
			return err
		}
		out[prefix+level+"/"+name] = strings.TrimSpace(string(data))
	}
	return nil
}

// shm sums every file in the pod's shared memory. A pod that shares the host's IPC has none of its own.
func (t taker) shm(out Facts, prefix, sandbox string) error {
	for _, m := range t.n.Shm {
		if filepath.Base(filepath.Dir(m.Target)) != sandbox {
			continue
		}
		top := t.l.Path(m.Target)
		return filepath.WalkDir(top, func(path string, d fs.DirEntry, err error) error {
			if err != nil || d.IsDir() {
				return err
			}
			value, err := sum(path, d.Type())
			out[prefix+"shm/"+strings.TrimPrefix(path, top+"/")] = value
			return err
		})
	}
	return nil
}

// sum is the size and CRC-32C of a file. Other things are named by kind: opening a pipe would hang.
func sum(path string, mode fs.FileMode) (string, error) {
	if !mode.IsRegular() {
		return "not a file: " + mode.String(), nil
	}
	f, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer f.Close()
	h := crc32.New(castagnoli)
	size, err := io.Copy(h, f)
	if err != nil {
		return "", fmt.Errorf("read %s: %w", path, err)
	}
	return fmt.Sprintf("size=%d crc=%08x", size, h.Sum32()), nil
}
