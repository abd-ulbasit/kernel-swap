package restore

import (
	"strconv"
	"strings"

	"github.com/abd-ulbasit/kernel-swap/internal/firewall"
	"github.com/abd-ulbasit/kernel-swap/internal/netset"
	"github.com/abd-ulbasit/kernel-swap/internal/save"
)

const bridge = "cni0"

// ip runs a list of ip commands, and stops at the first that fails.
func (x restorer) ip(commands ...[]string) error {
	for _, args := range commands {
		if err := x.command("ip", args...); err != nil {
			return err
		}
	}
	return nil
}

// networks makes the bridge and the pods' networks with the same names, addresses and sizes, so
// that the restored connections find their way.
func (x restorer) networks() error {
	var net save.Net
	if err := x.readJSON(save.NetFile, &net); err != nil {
		return err
	}
	commands := [][]string{{"link", "add", bridge, "type", "bridge"}}
	for _, a := range net.Bridge.Addrs {
		commands = append(commands, []string{"addr", "add", a, "dev", bridge})
	}
	commands = append(commands, []string{"link", "set", bridge, "address", net.Bridge.MAC, "mtu", strconv.Itoa(net.Bridge.MTU), "up"})
	if err := x.ip(commands...); err != nil {
		return err
	}
	for _, p := range net.Pods {
		if err := x.ip(podCommands(p)...); err != nil {
			return err
		}
		if err := x.podSettings(p); err != nil {
			return err
		}
		// Rules inside a pod's network do not come back by themselves, and nothing else shows it.
		if err := firewall.Load(x.ctx, x.r, p.NetNS, p.Firewall); err != nil {
			return err
		}
	}
	return nil
}

// podSettings runs before the sandboxes and again after them. When a sandbox starts, runc writes the
// settings that the pod asks for, in any order, and stops at the first that the kernel refuses. With all
// of them there already, none is refused. But a container of the pod may have changed one since it
// started, and that value has to win over the one runc writes.
func (x restorer) podSettings(p save.PodNet) error {
	return netset.Write(x.ctx, x.r, "/run/netns/"+p.NetNS, p.Settings)
}

func (x restorer) podSettingsAgain() error {
	var net save.Net
	if err := x.readJSON(save.NetFile, &net); err != nil {
		return err
	}
	for _, p := range net.Pods {
		if err := x.podSettings(p); err != nil {
			return err
		}
	}
	return nil
}

func podCommands(p save.PodNet) [][]string {
	ns, host := p.NetNS, p.Host.Name
	// The size is set on both sides: a pair with two sizes loses large packets without a word.
	out := [][]string{
		{"netns", "add", ns},
		{"link", "add", host, "type", "veth", "peer", "name", p.Eth.Name, "netns", ns},
		{"link", "set", host, "address", p.Host.MAC, "mtu", strconv.Itoa(p.Host.MTU), "master", bridge, "up"},
	}
	if p.Hairpin { // without it a pod cannot reach itself through its service
		out = append(out, []string{"link", "set", host, "type", "bridge_slave", "hairpin", "on"})
	}
	out = append(out,
		[]string{"-n", ns, "link", "set", "lo", "up"},
		[]string{"-n", ns, "link", "set", p.Eth.Name, "address", p.Eth.MAC, "mtu", strconv.Itoa(p.Eth.MTU), "up"})
	for _, a := range p.Eth.Addrs {
		out = append(out, []string{"-n", ns, "addr", "add", a, "dev", p.Eth.Name})
	}
	// A route through a gateway needs the route to the gateway first.
	for _, via := range []bool{false, true} {
		for _, route := range p.Routes {
			words := strings.Fields(route)
			if strings.Contains(route, " via ") == via {
				out = append(out, append([]string{"-n", ns, "route", "replace"}, words...))
			}
		}
	}
	return out
}
