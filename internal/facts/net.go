package facts

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"

	"github.com/abd-ulbasit/kernel-swap/internal/node"
)

// network takes what is inside the pod's network: sockets, addresses, routes, translated connections, rules.
func (t taker) network(out Facts, prefix, netns string) error {
	enter := "--net=" + netns
	release, err := os.ReadFile(t.l.Path("/proc/sys/kernel/osrelease"))
	if err != nil {
		return err
	}
	parse := func(data []byte) (map[string]string, error) {
		return parseSS(data, node.AtLeast(string(release), 6, 2)) // older ones do not tell the window
	}
	if err := t.command(out, prefix, parse, "nsenter", enter, "ss", "-H", "-O", "-t", "-u", "-a", "-n", "-i"); err != nil {
		return err
	}
	if err := t.command(out, prefix+"net/", parseAddr, "nsenter", enter, "ip", "-j", "addr"); err != nil {
		return err
	}
	if err := t.command(out, prefix+"net/", parseRoute, "nsenter", enter, "ip", "-j", "route"); err != nil {
		return err
	}
	if err := t.command(out, prefix+"nat/", parseConntrack, "nsenter", enter, "conntrack", "-L", "-o", "save"); err != nil {
		return err
	}
	return t.rules(out, prefix+"net/firewall/", filepath.Base(netns))
}

// smallWindow: an open connection that offers less than this crawls.
const smallWindow = 2048

// What stands behind an open connection. Without the second mark, a small window on an old kernel
// would look like one that the swap made small.
const (
	smallMark   = " window small"
	unknownMark = " window unknown"
)

// parseSS reads "ss -H -O -t -u -a -n -i": kind, state, two queues, local, peer, then details.
// TIME-WAIT is left out: it ends by itself. Every other state is a socket that has to live on.
// tells is whether this kernel tells the size of the window.
func parseSS(data []byte, tells bool) (map[string]string, error) {
	out := map[string]string{}
	unconnected := map[string]int{} // several sockets may share one address
	for _, line := range strings.Split(string(data), "\n") {
		f := strings.Fields(line)
		if len(f) == 0 {
			continue
		}
		if len(f) < 6 || f[0] != "tcp" && f[0] != "udp" {
			return nil, fmt.Errorf("not a socket line: %q", line)
		}
		kind, state, local, peer := f[0], f[1], f[4], f[5]
		var err error
		switch {
		case state == "TIME-WAIT":
		case state == "LISTEN":
			unconnected["listen/"+local]++
		case state == "UNCONN":
			unconnected[kind+"/"+local]++
		case kind == "tcp" && state == "ESTAB":
			var value string
			if value, err = established(f[6:], tells); err == nil {
				err = add(out, "tcp/"+local+">"+peer, value)
			}
		default:
			err = add(out, kind+"/"+local+">"+peer, state)
		}
		if err != nil {
			return nil, fmt.Errorf("%w in %q", err, line)
		}
	}
	return out, addCounts(out, unconnected)
}

func addCounts(out map[string]string, counts map[string]int) error {
	for key, n := range counts {
		value, _, _ := strings.Cut(key, "/")
		value = map[string]string{"listen": "LISTEN", "tcp": "UNCONN", "udp": "UNCONN"}[value]
		if n > 1 {
			value += " x" + strconv.Itoa(n)
		}
		if err := add(out, key, value); err != nil {
			return err
		}
	}
	return nil
}

// established is the value of an open TCP connection. One without a window scale or without a
// window in the list is as suspect as one with a small window.
func established(details []string, tells bool) (string, error) {
	value, scale, window := "ESTAB", false, uint64(0)
	for _, d := range details {
		if strings.HasPrefix(d, "wscale:") {
			value, scale = value+" "+d, true
		}
		if rest, ok := strings.CutPrefix(d, "rcv_wnd:"); ok {
			n, err := strconv.ParseUint(rest, 10, 64)
			if err != nil {
				return "", fmt.Errorf("bad %s", d)
			}
			window = n
		}
	}
	switch {
	case !scale, tells && window < smallWindow:
		value += smallMark
	case !tells:
		value += unknownMark
	}
	return value, nil
}

// parseAddr puts every interface of "ip -j addr" on one line, by name. Index numbers are left out.
func parseAddr(data []byte) (map[string]string, error) {
	var links []struct {
		Name  string   `json:"ifname"`
		MAC   string   `json:"address"`
		MTU   int      `json:"mtu"`
		Flags []string `json:"flags"`
		Info  []struct {
			Local  string `json:"local"`
			Prefix int    `json:"prefixlen"`
		} `json:"addr_info"`
	}
	if err := json.Unmarshal(data, &links); err != nil {
		return nil, err
	}
	var all []string
	for _, l := range links {
		var addrs []string
		for _, a := range l.Info {
			addrs = append(addrs, a.Local+"/"+strconv.Itoa(a.Prefix))
		}
		slices.Sort(addrs)
		state := "down"
		if slices.Contains(l.Flags, "UP") {
			state = "up"
		}
		all = append(all, fmt.Sprintf("%s mac=%s mtu=%d %s addr=%s", l.Name, l.MAC, l.MTU, state, strings.Join(addrs, ",")))
	}
	slices.Sort(all)
	return map[string]string{"addr": strings.Join(all, "; ")}, nil
}

// parseRoute gives one line per route of "ip -j route", in the kernel's order, without its flags.
func parseRoute(data []byte) (map[string]string, error) {
	var routes []map[string]any
	if err := json.Unmarshal(data, &routes); err != nil {
		return nil, err
	}
	out := map[string]string{}
	for i, r := range routes {
		delete(r, "flags") // "linkdown" and such come and go
		var words []string
		for name, value := range r {
			words = append(words, fmt.Sprintf("%s=%v", name, value))
		}
		slices.Sort(words)
		out["route/"+strconv.Itoa(i)] = strings.Join(words, " ")
	}
	return out, nil
}
