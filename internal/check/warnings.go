package check

import (
	"context"
	"encoding/json"
	"fmt"
	"net/netip"
	"slices"
	"strings"

	"github.com/abd-ulbasit/kernel-swap/internal/run"
)

// Warnings lists what will not stop a swap but should be said first.
func Warnings(ctx context.Context, r run.Runner) []string {
	names, err := sshTunnels(ctx, r)
	if err != nil {
		return []string{fmt.Sprintf("cannot tell whether ssh comes in through a tunnel: %v", err)}
	}
	var out []string
	for _, name := range names {
		out = append(out, "ssh comes in through the tunnel interface "+name+": your login may pause during the swap")
	}
	return out
}

// sshTunnels names the tunnel interfaces that hold the address of an open ssh login.
func sshTunnels(ctx context.Context, r run.Runner) ([]string, error) {
	sockets, err := r.Run(ctx, nil, "ss", "-H", "-t", "-n", "-p", "state", "established")
	if err != nil {
		return nil, err
	}
	data, err := r.Run(ctx, nil, "ip", "-j", "-d", "addr")
	if err != nil {
		return nil, err
	}
	var links []struct {
		Name string `json:"ifname"`
		Type string `json:"link_type"`
		Info []struct {
			Local string `json:"local"`
		} `json:"addr_info"`
	}
	if err := json.Unmarshal(data, &links); err != nil {
		return nil, fmt.Errorf("output of ip -j -d addr: %w", err)
	}
	logins := sshAddresses(string(sockets))
	var out []string
	for _, l := range links {
		// tun and wireguard devices have no link layer of their own.
		for _, a := range l.Info {
			if addr, err := netip.ParseAddr(a.Local); err == nil && l.Type == "none" && slices.Contains(logins, addr) {
				out = append(out, l.Name)
			}
		}
	}
	slices.Sort(out)
	return slices.Compact(out), nil
}

// sshAddresses reads our own address of every ssh connection: queues, local, peer, program.
func sshAddresses(sockets string) []netip.Addr {
	var out []netip.Addr
	for _, line := range strings.Split(sockets, "\n") {
		f := strings.Fields(line)
		if len(f) < 5 || !strings.Contains(f[4], `"sshd`) {
			continue
		}
		if local, err := netip.ParseAddrPort(f[2]); err == nil {
			out = append(out, local.Addr().Unmap())
		}
	}
	return out
}
