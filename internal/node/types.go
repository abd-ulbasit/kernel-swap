// Package node describes what runs on this machine, as read from k3s's folders.
// The plan stores these types, so a wrong field here is a pod that comes back wrong.
package node

// Layout is where k3s keeps things. Root is "/" on a real node and a test folder in tests.
type Layout struct{ Root string }

// Container is one sandbox or container of a pod.
type Container struct {
	ID, Kind, Name string // Kind: "sandbox" or "container"
	Bundle, Cgroup string // Cgroup: path below /sys/fs/cgroup
	Stdout, Stderr string // named pipes, "" if none
	Pid            int
}

// Pod is one pod. The sandbox comes first in Containers.
type Pod struct {
	Namespace, Name, UID, NetNS string
	HostNetwork                 bool
	Containers                  []Container
}

// Mount is one mount. Root is the path inside the source, for bind mounts.
type Mount struct{ Source, Target, Type, Options, Root string }

// Node is everything that runs on the machine.
type Node struct {
	Pods                        []Pod
	Overlays, Shm, Tmpfs, Binds []Mount
}
