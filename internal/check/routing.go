package check

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"net/netip"
	"os"
	"path/filepath"
	"strings"

	"github.com/abd-ulbasit/kernel-swap/internal/node"
	"github.com/abd-ulbasit/kernel-swap/internal/run"
)

// A question is one list that "ip -j" prints, and what may be in it. Only the main table of IPv4 is
// made again after the jump. Everything else must be what the kernel puts there by itself.
type question struct {
	args  string
	ipv6  bool // a kernel without IPv6 fails it
	what  string
	usual func(entry map[string]any) (bool, error)
}

var routingQuestions = []question{
	{args: "-j rule show", what: "routing rule", usual: usualRuleOf("0 local", "32766 main", "32767 default")},
	{args: "-6 -j rule show", ipv6: true, what: "routing rule", usual: usualRuleOf("0 local", "32766 main")},
	// -4: without it "table all" lists the IPv6 routes too.
	{args: "-4 -j route show table all", what: "route", usual: usualRoute4},
	{args: "-6 -j route show table all", ipv6: true, what: "route", usual: usualRoute6},
	{args: "-j neigh show nud permanent", what: "fixed neighbour entry",
		usual: func(map[string]any) (bool, error) { return false, nil }},
}

// routingReasons looks at the pod's rules, route tables and neighbour entries.
func routingReasons(ctx context.Context, r run.Runner, l node.Layout, netns string) ([]string, error) {
	ipv6 := true
	if _, err := os.Stat(l.Path("/proc/sys/net/ipv6")); errors.Is(err, fs.ErrNotExist) {
		ipv6 = false
	} else if err != nil {
		return nil, err
	}
	var out []string
	for _, q := range routingQuestions {
		if q.ipv6 && !ipv6 {
			continue
		}
		more, err := q.reasons(ctx, r, filepath.Base(netns))
		if err != nil {
			return nil, err
		}
		out = append(out, more...)
	}
	return out, nil
}

func (q question) reasons(ctx context.Context, r run.Runner, netns string) ([]string, error) {
	args := append([]string{"-n", netns}, strings.Fields(q.args)...)
	data, err := r.Run(ctx, nil, "ip", args...)
	if err != nil {
		return nil, fmt.Errorf("ip %s in %s: %w", q.args, netns, err)
	}
	var entries []json.RawMessage
	// ip can print nothing at all for an empty list.
	if len(bytes.TrimSpace(data)) > 0 {
		if err := json.Unmarshal(data, &entries); err != nil {
			return nil, fmt.Errorf("output of ip %s in %s: %w", q.args, netns, err)
		}
	}
	var out []string
	for _, raw := range entries {
		var entry map[string]any
		var text bytes.Buffer
		err := errors.Join(json.Unmarshal(raw, &entry), json.Compact(&text, raw))
		usual := false
		if err == nil {
			usual, err = q.usual(entry)
		}
		if err != nil {
			return nil, fmt.Errorf("output of ip %s in %s, entry %s: %w", q.args, netns, raw, err)
		}
		if !usual {
			out = append(out, "its network has the "+q.what+" "+text.String()+", which would be lost")
		}
	}
	return out, nil
}

// usualRuleOf accepts the rules the kernel starts with, each given as "priority table". A rule with
// anything more, such as a mark or a source, is another rule.
func usualRuleOf(usual ...string) func(map[string]any) (bool, error) {
	return func(entry map[string]any) (bool, error) {
		name := fmt.Sprintf("%v %v", entry["priority"], entry["table"])
		for _, u := range usual {
			if name == u && len(entry) == 3 && entry["src"] == "all" {
				return true, nil
			}
		}
		return false, nil
	}
}

// mainTable: ip leaves the field out for it.
func mainTable(entry map[string]any) bool { return entry["table"] == nil || entry["table"] == "main" }

// kernelsOwn is an entry that the kernel made for an address. "ip route add local" writes into the same
// table, and only says another protocol.
func kernelsOwn(entry map[string]any) bool {
	return entry["table"] == "local" && entry["protocol"] == "kernel"
}

// usualRoute4: the main table is made again, one line for one route. A route with several ways needs more.
func usualRoute4(entry map[string]any) (bool, error) {
	oneWay := entry["nexthops"] == nil && entry["nhid"] == nil
	return kernelsOwn(entry) || mainTable(entry) && oneWay, nil
}

// usualRoute6: IPv6 routes are not made again, so only those the kernel makes itself may be there:
// its local table, link-local, multicast, and the loopback's own ::1.
func usualRoute6(entry map[string]any) (bool, error) {
	if kernelsOwn(entry) || !mainTable(entry) {
		return kernelsOwn(entry), nil
	}
	if entry["gateway"] != nil || entry["nexthops"] != nil || entry["via"] != nil || entry["dst"] == "default" {
		return false, nil
	}
	dst := fmt.Sprint(entry["dst"])
	prefix, err := netip.ParsePrefix(dst)
	if err != nil {
		addr, bad := netip.ParseAddr(dst)
		if bad != nil {
			return false, fmt.Errorf("destination %q: %w", dst, bad)
		}
		prefix = netip.PrefixFrom(addr, addr.BitLen())
	}
	addr, bits := prefix.Addr(), prefix.Bits()
	return addr.IsLinkLocalUnicast() && addr.Is6() && bits >= 10 ||
		addr.IsMulticast() && addr.Is6() && bits >= 8 ||
		addr == netip.IPv6Loopback() && entry["dev"] == "lo", nil
}
