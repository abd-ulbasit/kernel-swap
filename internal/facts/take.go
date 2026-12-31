package facts

import (
	"context"
	"fmt"
	"os"
	"slices"
	"strings"
	"sync"

	"github.com/abd-ulbasit/kernel-swap/internal/node"
	"github.com/abd-ulbasit/kernel-swap/internal/run"
)

// atOnce is how many pods are read at the same time.
const atOnce = 8

// taker holds what one Take reads from.
type taker struct {
	ctx context.Context
	r   run.Runner
	l   node.Layout
	n   node.Node
}

// Take reads the facts now. It runs while clients wait, so it starts few commands.
// The pods themselves run: they can change what is read while it is read.
// Anything it cannot read is an error: a fact left out on both sides would look like no change.
func Take(ctx context.Context, r run.Runner, l node.Layout, n node.Node) (Facts, error) {
	t := taker{ctx, r, l, n}
	out := Facts{}
	if err := t.host(out); err != nil {
		return nil, fmt.Errorf("take facts of the host: %w", err)
	}
	pods, errs := t.allPods()
	for i, p := range n.Pods {
		if errs[i] != nil {
			return nil, fmt.Errorf("take facts of pod %s/%s: %w", p.Namespace, p.Name, errs[i])
		}
		// Two pods with one name would hide each other's lines.
		if err := addAll(out, "", pods[i]); err != nil {
			return nil, fmt.Errorf("take facts, two pods with one name: %w", err)
		}
	}
	return out, nil
}

// allPods reads every pod. The results are by position, so the order of work does not matter.
func (t taker) allPods() ([]Facts, []error) {
	pods := make([]Facts, len(t.n.Pods))
	errs := make([]error, len(t.n.Pods))
	free := make(chan struct{}, atOnce)
	var wg sync.WaitGroup
	for i, p := range t.n.Pods {
		free <- struct{}{}
		wg.Go(func() {
			defer func() { <-free }()
			pods[i] = Facts{}
			defer func() { // nobody else can catch it in here, and the pods are down
				if v := recover(); v != nil {
					errs[i] = fmt.Errorf("panic: %v", v)
				}
			}()
			errs[i] = t.pod(pods[i], p)
		})
	}
	wg.Wait()
	return pods, errs
}

func (t taker) pod(out Facts, p node.Pod) error {
	prefix := "pod/" + p.Namespace + "/" + p.Name + "/"
	for _, c := range p.Containers {
		if err := t.container(out, prefix, c); err != nil {
			return fmt.Errorf("container %s: %w", c.ID, err)
		}
	}
	if err := t.podCgroups(out, prefix, p.Containers); err != nil {
		return err
	}
	if len(p.Containers) > 0 && p.Containers[0].Kind == "sandbox" {
		if err := t.shm(out, prefix, p.Containers[0].ID); err != nil {
			return err
		}
	}
	if err := t.volumes(out, prefix, p); err != nil {
		return err
	}
	if err := t.sysctls(out, prefix, p); err != nil {
		return err
	}
	if p.HostNetwork {
		return nil
	}
	return t.network(out, prefix, p.NetNS)
}

func (t taker) container(out Facts, prefix string, c node.Container) error {
	name := c.Name
	if c.Kind == "sandbox" {
		name = "(sandbox)" // no container can have this name
	}
	base := prefix + "container/" + name + "/"
	if c.Ended {
		return add(out, base+"ended", c.ID)
	}
	if err := add(out, base+"id", c.ID); err != nil {
		return fmt.Errorf("two containers are called %s: %w", name, err)
	}
	if err := t.processes(out, base, c.Cgroup); err != nil {
		return err
	}
	if err := t.output(out, base, c.Pid); err != nil {
		return err
	}
	return t.mounts(out, base, c.Pid)
}

// host takes what belongs to no pod: CPUs, shared cgroups, address translation, the bridge of
// the pod network and the firewall.
func (t taker) host(out Facts) error {
	cpus, err := os.ReadFile(t.l.Path("/sys/devices/system/cpu/online"))
	if err != nil {
		return err
	}
	if err := add(out, "host/cpus", strings.TrimSpace(string(cpus))); err != nil {
		return err
	}
	if err := t.sharedCgroups(out); err != nil {
		return err
	}
	if err := t.hostNAT(out); err != nil {
		return err
	}
	if slices.ContainsFunc(t.n.Pods, func(p node.Pod) bool { return !p.HostNetwork }) {
		if err := t.command(out, "host/net/cni0/", parseAddr, "ip", "-j", "addr", "show", "dev", "cni0"); err != nil {
			return err
		}
	}
	if err := t.settings(out); err != nil {
		return err
	}
	return t.rules(out, "host/firewall/", "")
}

// command runs one command and adds what its parser makes of the output, below prefix.
func (t taker) command(out Facts, prefix string, parse func([]byte) (map[string]string, error), name string, args ...string) error {
	data, err := t.r.Run(t.ctx, nil, name, args...)
	if err != nil {
		return err
	}
	lines, err := parse(data)
	if err == nil {
		err = addAll(out, prefix, lines)
	}
	if err != nil {
		return fmt.Errorf("output of %s %s: %w", name, strings.Join(args, " "), err)
	}
	return nil
}
