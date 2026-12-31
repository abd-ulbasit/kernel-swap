package save

import (
	"fmt"
	"net"
	"net/netip"
	"strings"
)

func (s saver) conntrack() error {
	data, err := s.r.Run(s.ctx, nil, "conntrack", "-L", "-o", "save")
	if err != nil {
		return err
	}
	bridge, err := s.link("cni0")
	if err != nil {
		return err
	}
	kept, err := keptEntries(string(data), bridge.Addrs)
	if err != nil {
		return err
	}
	return s.write(ConntrackFile, []byte(kept))
}

// everywhere: inside a pod's own network every open connection is the pod's.
var everywhere = []string{"0.0.0.0/0", "::/0"}

// podConntrack saves what one pod network knows of its connections. k3s's load balancer pods and
// the proxies of a service mesh translate addresses in there. Without the entry, what the server
// sends next finds no way to the client.
func (s saver) podConntrack(netns string) error {
	data, err := s.r.Run(s.ctx, nil, "nsenter", "--net=/run/netns/"+netns, "conntrack", "-L", "-o", "save")
	if err != nil {
		return err
	}
	kept, err := keptEntries(string(data), everywhere)
	if err != nil || kept == "" {
		return err
	}
	return s.write(PodConntrackFile(netns), []byte(kept))
}

// keptEntries are the TCP entries a pod needs: all with translated addresses, and the open ones
// to or from the pod network. Open ones of the host itself are left out: their programs are gone,
// and one that is made again after the jump would make the load fail.
func keptEntries(text string, networks []string) (string, error) {
	var pods []netip.Prefix
	for _, a := range networks {
		p, err := netip.ParsePrefix(a)
		if err != nil {
			return "", fmt.Errorf("address of the pod network: %w", err)
		}
		pods = append(pods, p.Masked())
	}
	var out strings.Builder
	for _, line := range strings.Split(text, "\n") {
		words := strings.Fields(line)
		f := map[string]int{} // flag -> position of its value
		for i := 0; i+1 < len(words); i++ {
			if strings.HasPrefix(words[i], "-") {
				f[words[i]] = i + 1
			}
		}
		value := func(flag string) string {
			if i, ok := f[flag]; ok {
				return words[i]
			}
			return ""
		}
		nat := value("-g") != "" || value("-n") != ""
		open := value("--state") == "ESTABLISHED" && (within(pods, value("-s")) || within(pods, value("-d")))
		if value("-p") != "tcp" || !nat && !open {
			continue
		}
		// -L prints the translated port apart from the address, -R wants them together.
		for flag, port := range map[string]string{"-g": "--reply-port-src", "-n": "--reply-port-dst"} {
			if i, ok := f[flag]; ok && value(port) != "" {
				words[i] = net.JoinHostPort(words[i], value(port))
			}
		}
		out.WriteString(strings.Join(words, " ") + "\n")
	}
	return out.String(), nil
}

func within(prefixes []netip.Prefix, address string) bool {
	a, err := netip.ParseAddr(address)
	if err != nil {
		return false
	}
	for _, p := range prefixes {
		if p.Contains(a) {
			return true
		}
	}
	return false
}
