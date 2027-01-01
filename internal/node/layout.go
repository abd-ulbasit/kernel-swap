package node

import "path/filepath"

// The folders, as the node itself names them. Mount targets and netns paths use these names.
const (
	tasksDir      = "/run/k3s/containerd/io.containerd.runtime.v2.task/k8s.io"
	criDir        = "/run/k3s/containerd/io.containerd.grpc.v1.cri"
	sandboxesDir  = criDir + "/sandboxes"
	containersDir = criDir + "/containers"
	runcStateDir  = "/run/k3s/containerd/runc/k8s.io"
	binDir        = "/var/lib/rancher/k3s/data/current/bin"
	kubeletPods   = "/var/lib/kubelet/pods"
)

// Path is where to find a file of the node: the node's own path, below Root.
func (l Layout) Path(path string) string { return filepath.Join("/", l.Root, path) }

// Tasks holds one bundle folder per container.
func (l Layout) Tasks() string { return l.Path(tasksDir) }

// Sandboxes holds one folder per pod sandbox, with its shared memory.
func (l Layout) Sandboxes() string { return l.Path(sandboxesDir) }

// RuncState is where runc keeps what it knows about each container.
func (l Layout) RuncState() string { return l.Path(runcStateDir) }

// KubeletPods holds one folder per pod, with its volumes.
func (l Layout) KubeletPods() string { return l.Path(kubeletPods) }

// Bin is where k3s keeps the programs it brings.
func (l Layout) Bin() string { return l.Path(binDir) }
