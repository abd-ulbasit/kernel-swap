// Package restore rebuilds the node on the new kernel from the images, and can take it all down
// again. It runs before k3s: folders, mounts, networks and firewall first, then the processes.
// If it were wrong, pods would come back with missing files or cut connections, or a half built
// node would keep k3s from starting.
package restore

import (
	"context"
	"encoding/json"
	"fmt"
	"maps"
	"os"
	"path"
	"path/filepath"
	"slices"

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
		{"settings", x.settings},
		{"state", x.containerdFolder},
		{"flannel", x.flannel},
		{"mounts", x.containerMounts},
		{"tmpfs", x.tmpfs},
		{"binds", x.binds},
		{"network", x.networks},
		{"forwarding", func() error { return x.command("sysctl", "-qw", "net.ipv4.ip_forward=1") }},
		{"iptables", x.iptables},
		{"conntrack", x.conntrack},
		{"sandboxes", func() error { return x.sandboxes(pids) }},
		{"pod-settings", x.podSettingsAgain},
		{"containers", func() error { return x.containers(pids) }},
		{"cgroups", x.cgroups},
		{"wake", x.wake},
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

// Modules are loaded first. Without one of them nothing comes back, so check asks for them before.
var Modules = []string{"overlay", "br_netfilter", "veth", "nf_conntrack"}

func (x restorer) modules() error {
	return x.command("modprobe", append([]string{"-a"}, Modules...)...)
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

// settings puts the machine's own kernel settings back, before programs that rely on them run.
func (x restorer) settings() error {
	var saved map[string]string
	if err := x.readJSON(save.SettingsFile, &saved); err != nil {
		return err
	}
	for _, name := range slices.Sorted(maps.Keys(saved)) {
		now, ok, err := node.ReadSetting(x.l, name)
		if err != nil {
			return err
		}
		if !ok || now == saved[name] {
			continue
		}
		if err := node.WriteSetting(x.l, name, saved[name]); err != nil {
			return fmt.Errorf("set %s to %q: %w", name, saved[name], err)
		}
	}
	return nil
}

// conntrack loads the connections of the host, and those of each pod network that had some.
func (x restorer) conntrack() error {
	if err := x.command("conntrack", "-R", x.image(save.ConntrackFile)); err != nil {
		return err
	}
	for _, p := range x.n.Pods {
		file := x.image(save.PodConntrackFile(path.Base(p.NetNS)))
		if p.HostNetwork || !there(file) {
			continue
		}
		if err := x.command("nsenter", "--net=/run/netns/"+path.Base(p.NetNS), "conntrack", "-R", file); err != nil {
			return err
		}
	}
	return nil
}
