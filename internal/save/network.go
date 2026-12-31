package save

import (
	"encoding/json"
	"fmt"
	"path"
	"strings"

	"github.com/abd-ulbasit/kernel-swap/internal/firewall"
	"github.com/abd-ulbasit/kernel-swap/internal/netset"
)

// Link is a network interface. Addrs are those given to it, not the ones the kernel makes itself.
type Link struct {
	Name, MAC string
	MTU       int
	Addrs     []string
}

// PodNet is the network of one pod: the inside end, the outside end on the bridge, and the routes.
type PodNet struct {
	NetNS     string // its name, as "ip netns" knows it
	Eth, Host Link
	Hairpin   bool
	Routes    []string // as "ip route show" prints them
	Firewall  firewall.Rules
	Settings  map[string]string // kernel settings inside it, see package netset
}

// Net is the content of net.json. NodeAddrs are those of the interface of the default route.
type Net struct {
	Host      firewall.Rules // the host's packet rules
	Bridge    Link
	Pods      []PodNet
	NodeAddrs []string
}

// ipLink is one entry of "ip -j addr" or "ip -j -d link".
type ipLink struct {
	Index     int    `json:"ifindex"`
	PeerIndex int    `json:"link_index"`
	Name      string `json:"ifname"`
	MAC       string `json:"address"`
	MTU       int    `json:"mtu"`
	Master    string `json:"master"`
	Info      struct {
		Slave struct {
			Hairpin bool `json:"hairpin"`
		} `json:"info_slave_data"`
	} `json:"linkinfo"`
	Addrs []struct {
		Local  string `json:"local"`
		Prefix int    `json:"prefixlen"`
		Scope  string `json:"scope"`
	} `json:"addr_info"`
}

func (l ipLink) link() Link {
	out := Link{Name: l.Name, MAC: l.MAC, MTU: l.MTU}
	for _, a := range l.Addrs {
		if a.Scope == "global" {
			out.Addrs = append(out.Addrs, fmt.Sprintf("%s/%d", a.Local, a.Prefix))
		}
	}
	return out
}

func (s saver) ip(into any, args ...string) error {
	data, err := s.r.Run(s.ctx, nil, "ip", args...)
	if err != nil {
		return err
	}
	if err := json.Unmarshal(data, into); err != nil {
		return fmt.Errorf("output of ip %s: %w", strings.Join(args, " "), err)
	}
	return nil
}

// one runs an ip command that must print exactly one interface.
func (s saver) one(args ...string) (ipLink, error) {
	var out []ipLink
	if err := s.ip(&out, args...); err != nil {
		return ipLink{}, err
	}
	if len(out) != 1 {
		return ipLink{}, fmt.Errorf("ip %s shows %d interfaces, not one", strings.Join(args, " "), len(out))
	}
	return out[0], nil
}

func (s saver) link(name string) (Link, error) {
	l, err := s.one("-j", "addr", "show", "dev", name)
	return l.link(), err
}

func (s saver) network() error {
	var hosts []ipLink
	if err := s.ip(&hosts, "-j", "-d", "link", "show"); err != nil {
		return err
	}
	byIndex := map[int]ipLink{}
	for _, h := range hosts {
		byIndex[h.Index] = h
	}
	var out Net
	var err error
	if out.Host, err = firewall.Save(s.ctx, s.r, ""); err != nil {
		return err
	}
	if out.Bridge, err = s.link("cni0"); err != nil {
		return err
	}
	for _, p := range s.n.Pods {
		if p.HostNetwork {
			continue
		}
		pod, err := s.podNet(path.Base(p.NetNS), byIndex)
		if err != nil {
			return fmt.Errorf("network of pod %s/%s: %w", p.Namespace, p.Name, err)
		}
		if pod.Firewall, err = firewall.Save(s.ctx, s.r, pod.NetNS); err != nil {
			return fmt.Errorf("network of pod %s/%s: %w", p.Namespace, p.Name, err)
		}
		if pod.Settings, err = netset.Read(s.ctx, s.r, p.NetNS); err != nil {
			return fmt.Errorf("network of pod %s/%s: %w", p.Namespace, p.Name, err)
		}
		if err := s.podConntrack(pod.NetNS); err != nil {
			return fmt.Errorf("network of pod %s/%s: %w", p.Namespace, p.Name, err)
		}
		out.Pods = append(out.Pods, pod)
	}
	if out.NodeAddrs, err = s.nodeAddrs(); err != nil {
		return err
	}
	return s.writeJSON(NetFile, out)
}

func (s saver) podNet(ns string, hosts map[int]ipLink) (PodNet, error) {
	eth, err := s.one("-n", ns, "-j", "addr", "show", "dev", "eth0")
	if err != nil {
		return PodNet{}, err
	}
	host, ok := hosts[eth.PeerIndex]
	if !ok || host.Master != "cni0" {
		return PodNet{}, fmt.Errorf("the other end of eth0 (index %d) is not on cni0", eth.PeerIndex)
	}
	data, err := s.r.Run(s.ctx, nil, "ip", "-n", ns, "route", "show")
	if err != nil {
		return PodNet{}, err
	}
	pod := PodNet{NetNS: ns, Eth: eth.link(), Host: host.link(), Hairpin: host.Info.Slave.Hairpin}
	for _, line := range strings.Split(string(data), "\n") {
		// "linkdown" is a state, not a setting, and "ip route" does not take it.
		words := strings.Fields(strings.ReplaceAll(line, "linkdown", ""))
		if len(words) > 0 {
			pod.Routes = append(pod.Routes, strings.Join(words, " "))
		}
	}
	return pod, nil
}

func (s saver) nodeAddrs() ([]string, error) {
	var routes []struct{ Dev string }
	if err := s.ip(&routes, "-j", "route", "show", "default"); err != nil {
		return nil, err
	}
	if len(routes) == 0 {
		return nil, fmt.Errorf("the machine has no default route")
	}
	l, err := s.link(routes[0].Dev)
	return l.Addrs, err
}
