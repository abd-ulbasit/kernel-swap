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
)

// Read lists the pods and their mounts. It fails on anything it cannot read: a pod left out would be lost.
func Read(l Layout) (Node, error) {
	pods, err := readPods(l)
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

func readPods(l Layout) ([]Pod, error) {
	entries, err := os.ReadDir(l.Tasks())
	if err != nil {
		return nil, err
	}
	var bundles []bundle
	for _, e := range entries {
		b, err := readBundle(l, e.Name())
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

func readBundle(l Layout, id string) (bundle, error) {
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
	if err := readProcess(l, &c); err != nil {
		return bundle{}, fmt.Errorf("pod %s/%s, %s %s: %w", s.namespace, s.pod, s.kind, id, err)
	}
	if c.Stdout, c.Stderr, err = pipes(l, id); err != nil {
		return bundle{}, fmt.Errorf("pod %s/%s, %s %s: %w", s.namespace, s.pod, s.kind, id, err)
	}
	return bundle{s, c}, nil
}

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
		return fmt.Errorf("its process %d is gone: no file %s", c.Pid, file)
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
		return fmt.Errorf("%s: process %d is in cgroup %q, not in this container's", file, c.Pid, c.Cgroup)
	}
	return nil
}

// pipes finds the named pipes of the newest folder below the container's io folder. "" if none.
func pipes(l Layout, id string) (stdout, stderr string, err error) {
	dir := l.Path(filepath.Join(containersDir, id, "io"))
	newest, err := newestDir(dir)
	if err != nil || newest == "" {
		return "", "", err
	}
	find := func(path string) string {
		if info, e := os.Lstat(path); e == nil && info.Mode()&fs.ModeNamedPipe != 0 {
			return path
		} else if e != nil && !errors.Is(e, fs.ErrNotExist) {
			err = e
		}
		return ""
	}
	stdout = find(filepath.Join(newest, id+"-stdout"))
	stderr = find(filepath.Join(newest, id+"-stderr"))
	return stdout, stderr, err
}

// newestDir is the folder in dir that was changed last, or "" if dir has none or is not there.
func newestDir(dir string) (string, error) {
	entries, err := os.ReadDir(dir)
	if errors.Is(err, fs.ErrNotExist) {
		return "", nil
	}
	if err != nil {
		return "", err
	}
	var newest fs.FileInfo
	for _, e := range entries {
		info, err := e.Info()
		if err != nil {
			return "", err
		}
		if info.IsDir() && (newest == nil || info.ModTime().After(newest.ModTime())) {
			newest = info
		}
	}
	if newest == nil {
		return "", nil
	}
	return filepath.Join(dir, newest.Name()), nil
}
