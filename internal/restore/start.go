package restore

import (
	"errors"
	"fmt"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"

	"github.com/abd-ulbasit/kernel-swap/internal/hold"
	"github.com/abd-ulbasit/kernel-swap/internal/node"
	"github.com/abd-ulbasit/kernel-swap/internal/output"
	"github.com/abd-ulbasit/kernel-swap/internal/save"
	"github.com/abd-ulbasit/kernel-swap/internal/shim"
)

// atOnce is how many containers are started at a time.
const atOnce = 4

type started struct {
	pod node.Pod
	c   node.Container
}

func (x restorer) kind(sandbox bool) []started {
	var out []started
	for _, p := range x.n.Pods {
		for _, c := range p.Containers {
			if (c.Kind == "sandbox") == sandbox {
				out = append(out, started{p, c})
			}
		}
	}
	return out
}

// sandboxes are started fresh: they only hold namespaces. pids gets their new numbers.
func (x restorer) sandboxes(pids map[int]int) error {
	var mu sync.Mutex
	return save.Each(atOnce, x.kind(true), func(s started) error {
		if err := rewriteConfig(s.c, nil); err != nil {
			return err
		}
		pid, err := x.s.Start(x.ctx, x.container(s.c))
		if err != nil {
			return fmt.Errorf("pod %s/%s, sandbox: %w", s.pod.Namespace, s.pod.Name, err)
		}
		mu.Lock()
		defer mu.Unlock()
		pids[s.c.Pid] = pid
		return nil
	})
}

// container is c with what it had printed before the jump. save wrote a file for each pipe.
func (x restorer) container(c node.Container) shim.Container {
	out := shim.Container{ID: c.ID, Bundle: c.Bundle, Stdout: c.Stdout, Stderr: c.Stderr}
	if c.Stdout != "" {
		out.KeptStdout = x.image(output.File(c.ID, "stdout"))
	}
	if c.Stderr != "" {
		out.KeptStderr = x.image(output.File(c.ID, "stderr"))
	}
	return out
}

// containers brings the programs back, all of them asleep. What a pod sends to itself is blocked
// meanwhile: the kernel would answer for a program that is not there yet.
func (x restorer) containers(pids map[int]int) error {
	if err := x.keepAsleep(); err != nil {
		return err
	}
	if err := x.loopback(true); err != nil {
		return err
	}
	first, others := x.byTurn()
	for _, turn := range [][]started{first, others} {
		if err := x.restoreAll(turn, pids); err != nil {
			return err
		}
	}
	return x.loopback(false)
}

// loopback blocks or opens what a pod sends to itself, in pods with more than one container.
func (x restorer) loopback(block bool) error {
	for _, p := range x.n.Pods {
		if p.HostNetwork || len(p.Containers) < 3 { // the sandbox is one of them
			continue
		}
		if err := hold.Loopback(x.ctx, x.r, path.Base(p.NetNS), block); err != nil {
			return err
		}
	}
	return nil
}

// byTurn puts the container of each pod whose images hold what they share before the others, which
// may use it. See save.ipcOnce.
func (x restorer) byTurn() (first, others []started) {
	for _, s := range x.kind(false) {
		if save.SharedIPC(x.dir, s.c.ID) {
			first = append(first, s)
			continue
		}
		others = append(others, s)
	}
	return first, others
}

func (x restorer) restoreAll(turn []started, pids map[int]int) error {
	return save.Each(atOnce, turn, func(s started) error {
		err := rewriteConfig(s.c, pids)
		if err == nil {
			c := x.container(s.c)
			c.Image = x.image(filepath.Join("images", s.c.ID))
			_, err = x.s.Start(x.ctx, c)
		}
		if err != nil {
			return fmt.Errorf("pod %s/%s, container %q: %w", s.pod.Namespace, s.pod.Name, s.c.Name, err)
		}
		return nil
	})
}

var procNamespace = regexp.MustCompile(`^/proc/(\d+)/ns/`)

// rewriteConfig gives config.json the mount names CRIU saved, and for a container the sandbox's
// new process number.
func rewriteConfig(c node.Container, pids map[int]int) error {
	file := filepath.Join(c.Bundle, "config.json")
	data, err := os.ReadFile(file)
	if err != nil {
		return err
	}
	config, err := save.ReadJSON(data)
	if err != nil {
		return fmt.Errorf("%s: %w", file, err)
	}
	if _, err := save.FixDestinations(config["mounts"], filepath.Join(c.Bundle, "rootfs")); err != nil {
		return fmt.Errorf("%s: %w", file, err)
	}
	if pids != nil {
		if err := renumber(config, pids); err != nil {
			return fmt.Errorf("%s: %w", file, err)
		}
	}
	out, err := save.WriteJSON(config)
	if err != nil {
		return err
	}
	return save.Replace(file, out)
}

// renumber changes each namespace path once, from the old number: a new number may be the old
// number of another pod.
func renumber(config map[string]any, pids map[int]int) error {
	linux, _ := config["linux"].(map[string]any)
	list, ok := linux["namespaces"].([]any)
	if !ok {
		return errors.New("no namespaces")
	}
	for _, item := range slices.All(list) {
		ns, _ := item.(map[string]any)
		path, _ := ns["path"].(string)
		m := procNamespace.FindStringSubmatch(path)
		if m == nil {
			continue
		}
		old, err := strconv.Atoi(m[1])
		if err != nil {
			return err
		}
		pid, ok := pids[old]
		if !ok {
			return fmt.Errorf("namespace %s belongs to no sandbox of the plan", path)
		}
		ns["path"] = "/proc/" + strconv.Itoa(pid) + "/ns/" + strings.TrimPrefix(path, m[0])
	}
	return nil
}
