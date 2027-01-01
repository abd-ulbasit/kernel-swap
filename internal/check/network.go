package check

import (
	"context"
	"encoding/json"
	"fmt"
	"net/netip"
	"path/filepath"

	"github.com/abd-ulbasit/kernel-swap/internal/run"
)

// interfaceReasons: a pod's network is made again with loopback and eth0, and with IPv4 routes.
// Anything else in it would be missing after the jump, and then all pods start again.
func interfaceReasons(ctx context.Context, r run.Runner, netns string) ([]string, error) {
	data, err := r.Run(ctx, nil, "ip", "-n", filepath.Base(netns), "-j", "addr", "show")
	if err != nil {
		return nil, err
	}
	var links []struct {
		Name  string `json:"ifname"`
		Qdisc string `json:"qdisc"`
		Addrs []struct {
			Local string `json:"local"`
		} `json:"addr_info"`
	}
	if err := json.Unmarshal(data, &links); err != nil {
		return nil, fmt.Errorf("output of ip addr: %w", err)
	}
	var out []string
	seen := map[string]bool{}
	for _, l := range links {
		seen[l.Name] = true
		if l.Name != "lo" && l.Name != "eth0" {
			out = append(out, "its network has the interface "+l.Name+", which would be lost")
			continue
		}
		if l.Qdisc != "" && l.Qdisc != "noqueue" {
			out = append(out, fmt.Sprintf("its network has the queue setting %s on %s, which would be lost", l.Qdisc, l.Name))
		}
		for _, a := range l.Addrs {
			addr, err := netip.ParseAddr(a.Local)
			if err != nil {
				return nil, fmt.Errorf("address of %s: %w", l.Name, err)
			}
			usual := addr.Is4() || addr.IsLinkLocalUnicast() // the kernel makes the link-local one itself
			if l.Name == "lo" {
				usual = addr == netip.AddrFrom4([4]byte{127, 0, 0, 1}) || addr == netip.IPv6Loopback()
			}
			if !usual {
				out = append(out, fmt.Sprintf("its interface %s has the address %s, which would not work again", l.Name, addr))
			}
		}
	}
	if !seen["lo"] || !seen["eth0"] {
		return nil, fmt.Errorf("network %s shows no lo or no eth0: %.200q", netns, data)
	}
	return out, nil
}
