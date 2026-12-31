// Package restore rebuilds the node on the new kernel from the images, and can take it all down
// again. It runs before k3s: folders, mounts, networks and firewall first, then the processes.
// If it were wrong, pods would come back with missing files or cut connections, or a half built
// node would keep k3s from starting.
package restore

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"

	"github.com/abd-ulbasit/kernel-swap/internal/firewall"
	"github.com/abd-ulbasit/kernel-swap/internal/node"
	"github.com/abd-ulbasit/kernel-swap/internal/plan"
	"github.com/abd-ulbasit/kernel-swap/internal/run"
	"github.com/abd-ulbasit/kernel-swap/internal/save"
	"github.com/abd-ulbasit/kernel-swap/internal/shim"
)

// snapshots is where containerd's image layers are. Overlay options name them relative to it.
const snapshots = "/var/lib/rancher/k3s/agent/containerd/io.containerd.snapshotter.v1.overlayfs/snapshots"

// iptablesBoot keeps the new boot's own rules, so that Abort can put them back.
const iptablesBoot = "iptables.boot"

type restorer struct {
	ctx context.Context
	r   run.Runner
	l   node.Layout
	n   node.Node
	dir string
	s   shim.Starter
}

type step struct {
	name string // one word: it goes into the log when the step begins
	do   func() error
}

// pids gets the old number of each sandbox and its new one.
func (x restorer) steps(pids map[int]int) []step {
	return []step{
		{"modules", x.modules},
		{"state", x.containerdFolder},
		{"flannel", x.flannel},
		{"mounts", x.containerMounts},
		{"tmpfs", x.tmpfs},
		{"binds", x.binds},
		{"network", x.networks},
		{"forwarding", func() error { return x.command("sysctl", "-qw", "net.ipv4.ip_forward=1") }},
		{"iptables", x.iptables},
		{"conntrack", func() error { return x.command("conntrack", "-R", x.image(save.ConntrackFile)) }},
		{"sandboxes", func() error { return x.sandboxes(pids) }},
		{"containers", func() error { return x.containers(pids) }},
		{"cgroups", x.cgroups},
	}
}

// StepNames are the names Restore hands to log, in order.
func StepNames() []string {
	var out []string
	for _, s := range (restorer{}).steps(nil) {
		out = append(out, s.name)
	}
	return out
}

// Restore runs the steps in order and stops at the first error. log gets each step's name before
// the step runs. Call Abort after an error.
func Restore(ctx context.Context, r run.Runner, l node.Layout, p *plan.Plan, dir string, s shim.Starter, log func(string)) error {
	x := restorer{ctx, r, l, p.Node, dir, s}
	for _, step := range x.steps(map[int]int{}) {
		log(step.name)
		err := ctx.Err()
		if err == nil {
			err = step.do()
		}
		if err != nil {
			return fmt.Errorf("restore, %s: %w", step.name, err)
		}
	}
	return nil
}

func (x restorer) command(name string, args ...string) error {
	_, err := x.r.Run(x.ctx, nil, name, args...)
	return err
}

func (x restorer) image(name string) string { return filepath.Join(x.dir, name) }

func (x restorer) readJSON(name string, into any) error {
	data, err := os.ReadFile(x.image(name))
	if err != nil {
		return err
	}
	if err := json.Unmarshal(data, into); err != nil {
		return fmt.Errorf("%s: %w", name, err)
	}
	return nil
}

func (x restorer) modules() error {
	return x.command("modprobe", "-a", "overlay", "br_netfilter", "veth", "nf_conntrack")
}

// iptables loads the host's rules in every flavour they were saved in.
func (x restorer) iptables() error {
	var net save.Net
	if err := x.readJSON(save.NetFile, &net); err != nil {
		return err
	}
	current, err := firewall.Save(x.ctx, x.r, "")
	if err != nil {
		return err
	}
	data, err := json.Marshal(current)
	if err != nil {
		return err
	}
	// Written before the load: from here on Abort has rules to take out again.
	if err := os.WriteFile(x.image(iptablesBoot), data, 0o600); err != nil {
		return err
	}
	return firewall.Load(x.ctx, x.r, "", net.Host)
}
