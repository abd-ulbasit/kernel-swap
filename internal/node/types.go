// Package node describes what runs on this machine, as read from k3s's folders.
// The plan stores these types, so a wrong field here is a pod that comes back wrong.
package node

import "slices"

// Layout is where k3s keeps things. Root is "/" on a real node and a test folder in tests.
type Layout struct{ Root string }

// Container is one sandbox or container of a pod.
type Container struct {
	ID, Kind, Name string // Kind: "sandbox" or "container"
	Bundle, Cgroup string // Cgroup: path below /sys/fs/cgroup
	Stdout, Stderr string // named pipes, "" if none
	Pid            int
	Ended          bool `json:"-"` // only from ReadRestored
}

// Pod is one pod. The sandbox comes first in Containers.
type Pod struct {
	Namespace, Name, UID, NetNS string
	HostNetwork                 bool
	Containers                  []Container
}

// Mount is one mount. Root is the path inside the source, for bind mounts.
type Mount struct {
	Source, Target, Type, Options, Root string
	// Device is the file system's number, "0:53". It is only good until the next boot, so it is not saved.
	Device string `json:"-"`
}

// Node is everything that runs on the machine.
type Node struct {
	Pods                        []Pod
	Overlays, Shm, Tmpfs, Binds []Mount
}

// HasRootfs reports whether the container's own file system is among the mounts that are made again.
func (n Node) HasRootfs(id string) bool {
	return slices.ContainsFunc(n.Overlays, func(m Mount) bool { return m.Target == tasksDir+"/"+id+"/rootfs" })
}

// Programs are the containers of the pod without its sandbox, in which nothing runs.
func (p Pod) Programs() []Container {
	return slices.DeleteFunc(slices.Clone(p.Containers), func(c Container) bool { return c.Kind == "sandbox" })
}
