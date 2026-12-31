package node

import (
	"cmp"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"syscall"
	"time"
)

// Read lists the pods and their mounts. It fails on anything it cannot read: a pod left out would be lost.
func Read(l Layout) (Node, error) { return read(l, false) }

// ReadRestored is Read for the time between the restore and the start of k3s. A program may come to
// its end then, as that of a Job does, and nobody cleans up behind it. Such a container is marked.
func ReadRestored(l Layout) (Node, error) { return read(l, true) }

func read(l Layout, mayEnd bool) (Node, error) {
	pods, err := readPods(l, mayEnd)
	if err != nil {
		return Node{}, fmt.Errorf("read pods: %w", err)
	}
	n := Node{Pods: pods}
	if err := readMounts(l, &n); err != nil {
		return Node{}, fmt.Errorf("read mounts: %w", err)
	}
	return n, nil
}

type bundle struct {
	spec      spec
	container Container
}

func readPods(l Layout, mayEnd bool) ([]Pod, error) {
	entries, err := os.ReadDir(l.Tasks())
	if err != nil {
		return nil, err
	}
	var bundles []bundle
	for _, e := range entries {
		b, err := readBundle(l, e.Name(), mayEnd)
		if err != nil {
			return nil, err
		}
		bundles = append(bundles, b)
	}
	return group(bundles)
}

// group puts each container with its sandbox, in a fixed order.
func group(bundles []bundle) ([]Pod, error) {
	// "sandbox" sorts after "container", so sandboxes are taken first by hand.
	slices.SortFunc(bundles, func(a, b bundle) int {
		return cmp.Or(cmp.Compare(b.spec.kind, a.spec.kind),
			cmp.Compare(a.spec.name, b.spec.name), cmp.Compare(a.container.ID, b.container.ID))
	})
	pods := map[string]*Pod{}
	for _, b := range bundles {
		s := b.spec
		if s.kind == "sandbox" {
			pods[s.sandboxID] = &Pod{Namespace: s.namespace, Name: s.pod, UID: s.uid,
				NetNS: s.netns, HostNetwork: s.netns == ""}
		}
		p := pods[s.sandboxID]
		if p == nil {
			return nil, fmt.Errorf("pod %s/%s: container %s has no sandbox bundle %s", s.namespace, s.pod, b.container.ID, s.sandboxID)
		}
		p.Containers = append(p.Containers, b.container)
	}
	var out []Pod
	for _, p := range pods {
		out = append(out, *p)
	}
	slices.SortFunc(out, func(a, b Pod) int {
		return cmp.Or(cmp.Compare(a.Namespace, b.Namespace), cmp.Compare(a.Name, b.Name), cmp.Compare(a.UID, b.UID))
	})
	return out, nil
}

func readBundle(l Layout, id string, mayEnd bool) (bundle, error) {
	dir := filepath.Join(l.Tasks(), id)
	config := filepath.Join(dir, "config.json")
	data, err := os.ReadFile(config)
	if err != nil {
		return bundle{}, err
	}
	s, err := parseSpec(data)
	if err != nil {
		return bundle{}, fmt.Errorf("%s: %w", config, err)
	}
	c := Container{ID: id, Kind: s.kind, Name: s.name, Bundle: dir}
	if s.kind == "sandbox" {
		c.Name = ""
	}
	err = readProcess(l, &c)
	if mayEnd && s.kind == "container" && errors.Is(err, errEnded) {
		c.Ended, c.Pid, c.Cgroup, err = true, 0, "", nil
	}
	if err != nil {
		return bundle{}, fmt.Errorf("pod %s/%s, %s %s: %w", s.namespace, s.pod, s.kind, id, err)
	}
	if c.Stdout, c.Stderr, err = pipes(l, id); err != nil {
		return bundle{}, fmt.Errorf("pod %s/%s, %s %s: %w", s.namespace, s.pod, s.kind, id, err)
	}
	return bundle{s, c}, nil
}

var errEnded = errors.New("it has ended")

// readProcess fills Pid and Cgroup from init.pid and /proc.
func readProcess(l Layout, c *Container) error {
	pidFile := filepath.Join(c.Bundle, "init.pid")
	data, err := os.ReadFile(pidFile)
	if errors.Is(err, fs.ErrNotExist) {
		return fmt.Errorf("it never started: no file %s", pidFile)
	}
	if err != nil {
		return err
	}
	c.Pid, err = strconv.Atoi(strings.TrimSpace(string(data)))
	if err != nil || c.Pid <= 0 {
		return fmt.Errorf("%s: %q is not a process number", pidFile, data)
	}
	file := l.Path(fmt.Sprintf("/proc/%d/cgroup", c.Pid))
	data, err = os.ReadFile(file)
	if errors.Is(err, fs.ErrNotExist) {
		return fmt.Errorf("its process %d is gone, no file %s: %w", c.Pid, file, errEnded)
	}
	if err != nil {
		return err
	}
	for _, line := range strings.Split(string(data), "\n") {
		if path, ok := strings.CutPrefix(line, "0::/"); ok {
			c.Cgroup = path
		}
	}
	// The number may have gone to another program. Its cgroup would not carry this ID.
	if !strings.Contains(c.Cgroup, c.ID) {
		return fmt.Errorf("%s: process %d is in cgroup %q, not in this container's: %w", file, c.Pid, c.Cgroup, errEnded)
	}
	return nil
}

// pipes finds the named pipes the container writes its output to: the newest pair below its io
// folder that carries its ID. "" if there is none.
//
// Every "kubectl exec" and every health check by exec makes a folder of its own beside it, with
// another ID in the names. The newest folder is often one of those. A pod restored with such a
// folder's empty answer writes its log to nowhere, and looks fine.
func pipes(l Layout, id string) (stdout, stderr string, err error) {
	dir := l.Path(filepath.Join(containersDir, id, "io"))
	if stdout, err = newestPipe(dir, id+"-stdout"); err == nil {
		stderr, err = newestPipe(dir, id+"-stderr")
	}
	return stdout, stderr, err
}

// newestPipe is the named pipe that was made last among <dir>/*/<name>. A folder of a health check
// may vanish while this looks.
func newestPipe(dir, name string) (string, error) {
	folders, err := os.ReadDir(dir)
	if errors.Is(err, fs.ErrNotExist) {
		return "", nil
	}
	if err != nil {
		return "", err
	}
	var path string
	var made time.Time
	for _, f := range folders {
		at := filepath.Join(dir, f.Name(), name)
		info, err := os.Lstat(at)
		if errors.Is(err, fs.ErrNotExist) || errors.Is(err, syscall.ENOTDIR) {
			continue
		}
		if err != nil {
			return "", err
		}
		if info.Mode()&fs.ModeNamedPipe != 0 && (path == "" || info.ModTime().After(made)) {
			path, made = at, info.ModTime()
		}
	}
	return path, nil
}
