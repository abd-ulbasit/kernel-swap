package restore

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"
	"syscall"
	"time"

	"github.com/abd-ulbasit/kernel-swap/internal/firewall"
	"github.com/abd-ulbasit/kernel-swap/internal/node"
	"github.com/abd-ulbasit/kernel-swap/internal/plan"
	"github.com/abd-ulbasit/kernel-swap/internal/run"
	"github.com/abd-ulbasit/kernel-swap/internal/save"
)

// Abort takes down whatever Restore built, so that k3s can start as after a normal boot. It does
// not know how far Restore came: every part looks first. It goes on after errors, and may run twice.
func Abort(ctx context.Context, r run.Runner, l node.Layout, p *plan.Plan, dir string) error {
	x := restorer{ctx: ctx, r: r, l: l, n: p.Node, dir: dir}
	err := errors.Join(
		// First those that could still start a process after the kill. The brackets keep the
		// patterns from matching this command itself.
		x.command("sh", "-c", `pkill -KILL -f "$0" || test $? = 1`, "[c]ontainerd-shim-runc-v2 -namespace k8s.io|[r]unc --root /run/containerd|[c]riu "),
		x.killPods(),
		x.unmountAll(),
		x.removeNetworks(),
		x.removeFolders(),
		x.removeRules(),
		x.forgetAsleep(),
	)
	if err != nil {
		return fmt.Errorf("undo the restore: %w", err)
	}
	return nil
}

// killPods ends every process of every pod, and waits until they are gone.
func (x restorer) killPods() error {
	slice := x.l.Path("/sys/fs/cgroup/kubepods.slice")
	if _, err := os.Lstat(slice); errors.Is(err, fs.ErrNotExist) {
		return nil // nothing was started
	}
	if err := setFile(filepath.Join(slice, "cgroup.kill"), "1"); err != nil {
		return err
	}
	for range 100 {
		data, err := os.ReadFile(filepath.Join(slice, "cgroup.events"))
		// systemd removes a group as soon as nobody is in it. Only an empty one can be removed.
		if errors.Is(err, fs.ErrNotExist) || errors.Is(err, syscall.ENODEV) {
			return nil
		}
		if err != nil {
			return err
		}
		if strings.Contains(string(data), "populated 0") {
			return nil
		}
		time.Sleep(50 * time.Millisecond)
	}
	return errors.New("processes below kubepods.slice are still there after they were killed")
}

func setFile(file, value string) error {
	f, err := os.OpenFile(file, os.O_WRONLY, 0)
	if err != nil {
		return err
	}
	_, err = f.WriteString(value)
	return errors.Join(err, f.Close())
}

// mountTargets lists what is mounted now.
func (x restorer) mountTargets() ([]string, error) {
	file := x.l.Path("/proc/self/mountinfo")
	data, err := os.ReadFile(file)
	if err != nil {
		return nil, err
	}
	mounts, err := node.ParseMountinfo(data)
	if err != nil {
		return nil, err
	}
	var out []string
	for _, m := range mounts {
		out = append(out, m.Target)
	}
	return out, nil
}

// unmountAll goes through the plan's mounts backwards: what was mounted last may sit on the others.
func (x restorer) unmountAll() error {
	var errs []error
	for _, list := range [][]node.Mount{x.n.Binds, x.n.Tmpfs, x.n.Shm, x.n.Overlays} {
		for _, m := range slices.Backward(list) {
			mounted, err := x.mountTargets()
			if err != nil {
				return err
			}
			// mountinfo of a test names the folders below Root.
			if slices.Contains(mounted, x.l.Path(m.Target)) {
				errs = append(errs, x.command("umount", "-R", "-l", x.l.Path(m.Target)))
			}
		}
	}
	return errors.Join(errs...)
}

func there(file string) bool {
	_, err := os.Lstat(file)
	return err == nil
}

// removeNetworks deletes the pods' networks, which takes the pairs with them, and the bridge.
func (x restorer) removeNetworks() error {
	var errs []error
	for _, p := range x.n.Pods {
		if p.HostNetwork {
			continue
		}
		if name := path.Base(p.NetNS); there(x.l.Path("/run/netns/" + name)) {
			errs = append(errs, x.command("ip", "netns", "delete", name))
		}
	}
	if there(x.l.Path("/sys/class/net/" + bridge)) {
		errs = append(errs, x.command("ip", "link", "delete", bridge))
	}
	return errors.Join(errs...)
}

// removeFolders deletes what a normal boot would not have. Never with something still mounted
// below: deleting would go into the volume and delete its files.
func (x restorer) removeFolders() error {
	mounted, err := x.mountTargets()
	if err != nil {
		return err
	}
	var errs []error
	for _, folder := range []string{save.Containerd, save.RuncRoot, save.Flannel} {
		full := x.l.Path(folder)
		if i := slices.IndexFunc(mounted, func(m string) bool { return m == full || strings.HasPrefix(m, full+"/") }); i >= 0 {
			errs = append(errs, fmt.Errorf("%s is not removed: %s is still mounted", full, mounted[i]))
			continue
		}
		errs = append(errs, os.RemoveAll(full))
	}
	return errors.Join(errs...)
}

// removeRules takes out the loaded firewall rules and connections, and puts the new boot's own
// rules back. Without the copy of those, nothing was loaded.
func (x restorer) removeRules() error {
	data, err := os.ReadFile(x.image(iptablesBoot))
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	var own firewall.Rules
	if err := json.Unmarshal(data, &own); err != nil {
		return fmt.Errorf("%s: %w", iptablesBoot, err)
	}
	var net save.Net
	if err := x.readJSON(save.NetFile, &net); err != nil {
		return err
	}
	now, err := firewall.Save(x.ctx, x.r, "")
	errs := []error{err}
	for _, flavour := range slices.Sorted(maps.Keys(net.Host)) {
		errs = append(errs, x.flush(flavour, net.Host[flavour]))
	}
	errs = append(errs, firewall.Load(x.ctx, x.r, "", firewall.Merge(own, net.Host, now)), x.command("conntrack", "-F"))
	return errors.Join(errs...)
}

// flush empties the tables that were loaded into one flavour.
func (x restorer) flush(flavour, loaded string) error {
	var errs []error
	for _, line := range strings.Split(loaded, "\n") {
		table, ok := strings.CutPrefix(line, "*")
		if !ok {
			continue
		}
		errs = append(errs, x.command(flavour, "-t", table, "-F"), x.command(flavour, "-t", table, "-X"))
		if table == "filter" { // flushing keeps a policy that drops everything
			for _, chain := range []string{"INPUT", "FORWARD", "OUTPUT"} {
				errs = append(errs, x.command(flavour, "-P", chain, "ACCEPT"))
			}
		}
	}
	return errors.Join(errs...)
}
