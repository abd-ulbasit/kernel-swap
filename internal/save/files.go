package save

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/abd-ulbasit/kernel-swap/internal/node"
)

// The files Save writes into the folder. restore reads them.
const (
	NetFile       = "net.json"
	ConntrackFile = "conntrack"
	CgroupFile    = "cgroups.json"
	BindFile      = "binds.json"
	SettingsFile  = "settings.json"
	RunTar        = "run.tar"
	FlannelTar    = "flannel.tar"
)

// Containerd and Flannel are the folders in memory that are saved whole.
const (
	Containerd = "/run/k3s/containerd"
	Flannel    = "/run/flannel"
)

// ShmTar and TmpfsTar name the archive of the nth mount of node.Node.Shm and .Tmpfs.
func ShmTar(n int) string   { return fmt.Sprintf("shm.%d.tar", n) }
func TmpfsTar(n int) string { return fmt.Sprintf("tmpfs.%d.tar", n) }

// TarKeep makes tar keep what it leaves out by itself: access lists and extended attributes, such as the
// right of a program to open a low port. Packing and unpacking both need it.
var TarKeep = []string{"--numeric-owner", "--acls", "--xattrs", "--xattrs-include=*"}

func (s saver) tar(folder, name string, more ...string) error {
	args := []string{"-C", s.l.Path(folder), "-cpf", filepath.Join(s.dir, name), "--sparse"}
	_, err := s.r.Run(s.ctx, nil, "tar", slices.Concat(args, TarKeep, more, []string{"."})...)
	return err
}

func (s saver) memoryMounts() error {
	for i, m := range s.n.Shm {
		if err := s.tar(m.Target, ShmTar(i)); err != nil {
			return err
		}
	}
	for i, m := range s.n.Tmpfs {
		if err := s.tar(m.Target, TmpfsTar(i)); err != nil {
			return err
		}
	}
	return nil
}

// folders saves containerd's and flannel's folders. One file system: the pods' own mounts below
// them are saved by other means. tar leaves sockets out by itself.
func (s saver) folders() error {
	if err := s.tar(Containerd, RunTar, "--one-file-system"); err != nil {
		return err
	}
	return s.tar(Flannel, FlannelTar)
}

func (s saver) write(name string, data []byte) error {
	return os.WriteFile(filepath.Join(s.dir, name), data, 0o600)
}

func (s saver) writeJSON(name string, v any) error {
	data, err := json.Marshal(v)
	if err != nil {
		return err
	}
	return s.write(name, data)
}

// CgroupValues are the settings that are written back after a restore. The kubelet limits the CPUs of
// all pods together with cpuset.cpus, and nobody else sets it again before k3s starts.
var CgroupValues = []string{"cpu.weight", "cpu.max", "memory.max", "memory.high", "memory.low",
	"memory.min", "memory.swap.max", "memory.oom.group", "pids.max", "cpuset.cpus", "cpuset.mems"}

// cgroups keeps the settings of every level below the pods' slice, keyed by path below /sys/fs/cgroup.
func (s saver) cgroups() error {
	root := s.l.Path("/sys/fs/cgroup")
	values := map[string]string{}
	err := filepath.WalkDir(filepath.Join(root, "kubepods.slice"), func(file string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() || !slices.Contains(CgroupValues, d.Name()) {
			return err
		}
		data, err := os.ReadFile(file)
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(root, file)
		values[rel] = strings.TrimSpace(string(data))
		return err
	})
	if err == nil && len(values) == 0 {
		err = errors.New("no cgroup settings found below kubepods.slice")
	}
	if err != nil {
		return err
	}
	return s.writeJSON(CgroupFile, values)
}

// PodConntrackFile holds the connections that a pod's own network translates. netns is its name.
func PodConntrackFile(netns string) string { return ConntrackFile + "." + netns }

// settings keeps the machine's kernel settings that containers may have changed.
func (s saver) settings() error {
	out := map[string]string{}
	for _, name := range node.HostSettings {
		value, ok, err := node.ReadSetting(s.l, name)
		if err != nil {
			return err
		}
		if ok {
			out[name] = value
		}
	}
	return s.writeJSON(SettingsFile, out)
}
