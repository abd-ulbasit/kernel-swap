package firewall

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"

	"github.com/abd-ulbasit/kernel-swap/internal/run"
)

// Foreign gives a reason if the network has nft tables that iptables-nft did not make: they would be
// lost. "" means none. nft warns that a table is "managed by iptables-nft" from its names alone, and
// iptables-nft-save then prints what it does not understand as a broader rule (a set match becomes no
// match at all). So a table passes only if everything in it is something iptables-nft makes.
func Foreign(ctx context.Context, r run.Runner, netns string) (string, error) {
	data, err := command(ctx, r, netns, nil, "nft", "-j", "list", "ruleset")
	if err == nil {
		var reason string
		if reason, err = judge(data); err == nil {
			return reason, nil
		}
	}
	return "", fmt.Errorf("look for nft tables in network %q: %w", netns, err)
}

type object struct {
	Family, Table, Name, Hook string
	Expr                      []map[string]json.RawMessage
}

func judge(data []byte) (string, error) {
	var list struct{ Nftables []map[string]object }
	if err := json.Unmarshal(data, &list); err != nil {
		return "", err
	}
	if len(list.Nftables) == 0 {
		return "", errors.New("nft printed no list")
	}
	var bad []string
	for _, entry := range list.Nftables {
		for kind, o := range entry {
			table := o.Table
			if kind == "table" {
				table = o.Name
			}
			ours := table == "kernel_swap_hold" || strings.HasPrefix(table, "CRIU-")
			if kind != "metainfo" && !ours && !iptables(kind, table, o) {
				bad = append(bad, "nft table "+o.Family+" "+table)
			}
		}
	}
	slices.Sort(bad)
	if bad = slices.Compact(bad); len(bad) == 0 {
		return "", nil
	}
	return "it has rules that iptables-nft did not make, which would be lost: " + strings.Join(bad, ", "), nil
}

var (
	tables = []string{"filter", "nat", "mangle", "raw", "security"}
	hooks  = []string{"PREROUTING", "INPUT", "FORWARD", "OUTPUT", "POSTROUTING"}
)

// iptables reports whether this is something iptables-nft makes. Unknown means no.
func iptables(kind, table string, o object) bool {
	if o.Family != "ip" && o.Family != "ip6" || !slices.Contains(tables, table) {
		return false
	}
	switch kind {
	case "table":
		return true
	case "chain":
		return o.Hook == "" || slices.Contains(hooks, o.Name) && o.Hook == strings.ToLower(o.Name)
	case "rule":
		return iptablesRule(o.Expr)
	}
	return false // sets, maps, flow tables and named objects
}

// iptablesRule: iptables-nft gives every rule a counter, and uses few statements of its own.
func iptablesRule(expr []map[string]json.RawMessage) bool {
	counted := false
	for _, statement := range expr {
		for name, value := range statement {
			switch name {
			case "counter":
				counted = true
			case "match":
				if !iptablesMatch(value) {
					return false
				}
			case "accept", "drop", "return", "jump", "goto", "xt", "limit", "log", "reject":
			default:
				return false
			}
		}
	}
	return counted
}

// The packet fields iptables can name without an extension.
var fields = []string{
	"ip saddr", "ip daddr", "ip protocol", "ip6 saddr", "ip6 daddr", "ip6 nexthdr",
	"tcp flags", "ip frag-off", "tcp sport", "tcp dport", "udp sport", "udp dport", "sctp sport", "sctp dport", "th sport", "th dport",
}

func iptablesMatch(value json.RawMessage) bool {
	var m struct {
		Left, Right json.RawMessage
	}
	var right any
	if json.Unmarshal(value, &m) != nil || json.Unmarshal(m.Right, &right) != nil {
		return false
	}
	// A set, by name or written out, is beyond iptables.
	if s, ok := right.(string); ok && strings.HasPrefix(s, "@") {
		return false
	}
	if o, ok := right.(map[string]any); ok && o["set"] != nil {
		return false
	}
	return iptablesLeft(m.Left)
}

// iptablesLeft is what a match looks at: a packet field or a meta value, perhaps behind a mask.
func iptablesLeft(value json.RawMessage) bool {
	var left struct {
		Payload *struct{ Protocol, Field string }
		Meta    *struct{ Key string }
		Masked  []json.RawMessage `json:"&"`
	}
	if json.Unmarshal(value, &left) != nil {
		return false
	}
	switch {
	case left.Payload != nil:
		return slices.Contains(fields, left.Payload.Protocol+" "+left.Payload.Field)
	case left.Meta != nil:
		return slices.Contains([]string{"iifname", "oifname", "l4proto", "mark"}, left.Meta.Key)
	}
	return len(left.Masked) == 2 && iptablesLeft(left.Masked[0])
}
