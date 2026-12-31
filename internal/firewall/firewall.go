// Package firewall saves and loads the packet rules of one network: the host's, or a pod's own.
// It exists because pods can have rules inside their network, which do not survive the kernel.
// Rules live in two places that cannot see each other, nft and legacy, each for IPv4 and IPv6.
// If it were wrong, a pod would come back without its rules while every other check says "same".
package firewall

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"slices"
	"strings"

	"github.com/abd-ulbasit/kernel-swap/internal/run"
)

// Rules is keyed by flavour. The value is what <key>-save prints, without comments and counters.
type Rules map[string]string

// ErrSets: k3s writes such rules for a NetworkPolicy.
var ErrSets = errors.New("the firewall rules use IP sets, as those of a NetworkPolicy do, and those are not carried over")

var flavours = []string{"iptables-nft", "iptables-legacy", "ip6tables-nft", "ip6tables-legacy"}

// command runs a program on the host, or inside the network called netns.
func command(ctx context.Context, r run.Runner, netns string, stdin []byte, name string, args ...string) ([]byte, error) {
	if netns == "" {
		return r.Run(ctx, stdin, name, args...)
	}
	if strings.Contains(netns, "/") || netns == ".." || netns == "." {
		return nil, fmt.Errorf("%q is not the name of a network namespace", netns)
	}
	return r.Run(ctx, stdin, "nsenter", append([]string{"--net=/run/netns/" + netns, name}, args...)...)
}

// Save reads all four flavours. netns "" is the host. Flavours with nothing in them are left out.
func Save(ctx context.Context, r run.Runner, netns string) (Rules, error) {
	out := Rules{}
	for _, flavour := range flavours {
		data, err := command(ctx, r, netns, nil, flavour+"-save")
		if err != nil {
			return nil, fmt.Errorf("save the %s rules of network %q: %w", flavour, netns, err)
		}
		text, err := tidy(string(data))
		if err != nil {
			return nil, fmt.Errorf("save the %s rules of network %q: %w", flavour, netns, err)
		}
		if len(Lines(Rules{flavour: text})) > 0 {
			out[flavour] = text
		}
	}
	return out, nil
}

// Load puts the rules back, one input per flavour. Each table in the input is replaced.
func Load(ctx context.Context, r run.Runner, netns string, rules Rules) error {
	for flavour := range rules {
		if !slices.Contains(flavours, flavour) {
			return fmt.Errorf("load firewall rules: unknown flavour %q", flavour)
		}
	}
	for _, flavour := range slices.Sorted(maps.Keys(rules)) {
		if _, err := command(ctx, r, netns, []byte(rules[flavour]), flavour+"-restore"); err != nil {
			return fmt.Errorf("load the %s rules into network %q: %w", flavour, netns, err)
		}
	}
	return nil
}

// tidy checks that text is what a save prints, and drops what changes by itself or cannot be loaded.
func tidy(text string) (string, error) {
	var out strings.Builder
	open := false
	for _, line := range strings.Split(text, "\n") {
		// iptables-nft-save gives up on a table with one of these, and still exits 0.
		if strings.HasPrefix(line, "#") && strings.Contains(line, "incompatible") {
			return "", fmt.Errorf("the save left a table out: %q", line)
		}
		line = uncounted(line)
		switch {
		case line == "" || strings.HasPrefix(line, "#"):
			continue
		case strings.HasPrefix(line, "*"):
			open = true
		case line == "COMMIT" && open:
			open = false
		case strings.HasPrefix(line, ":") && open:
			if f := strings.Fields(line); len(f) >= 2 {
				line = f[0] + " " + f[1] + " [0:0]"
			}
		case strings.HasPrefix(line, "-A ") && open:
			// Rules that count with nfacct name a counter the new kernel does not have.
			if strings.Contains(line+" ", " -m nfacct ") {
				continue
			}
			// The sets live outside of the rules, and a load of rules without their sets fails.
			if strings.Contains(line, " --match-set ") {
				return "", fmt.Errorf("%w: %q", ErrSets, line)
			}
		default:
			return "", fmt.Errorf("not a line of a save: %q", line)
		}
		out.WriteString(line + "\n")
	}
	if open {
		return "", fmt.Errorf("the save ends inside a table")
	}
	return out.String(), nil
}

// uncounted takes the "[packets:bytes] " from the front of a rule.
func uncounted(line string) string {
	for strings.HasPrefix(line, "[") {
		_, rest, found := strings.Cut(line, "] ")
		if !found {
			break
		}
		line = rest
	}
	return line
}

// Lines is the rules as they are compared: per flavour and table, the chains whose policy is not
// ACCEPT, then the rules, grouped by chain and in their order. Empty chains do not count.
func Lines(rules Rules) []string {
	var out []string
	for _, flavour := range slices.Sorted(maps.Keys(rules)) {
		tables := map[string][]string{}
		table := ""
		for _, line := range strings.Split(rules[flavour], "\n") {
			line = uncounted(line)
			f := strings.Fields(line)
			switch {
			case strings.HasPrefix(line, "*"):
				table = line[1:]
			case strings.HasPrefix(line, ":") && len(f) >= 2 && f[1] != "ACCEPT" && f[1] != "-":
				tables[table] = append(tables[table], f[0]+" "+f[1])
			case strings.HasPrefix(line, "-A ") && len(f) >= 2:
				tables[table] = append(tables[table], line)
			}
		}
		for _, table := range slices.Sorted(maps.Keys(tables)) {
			slices.SortStableFunc(tables[table], byChain)
			for _, line := range tables[table] {
				out = append(out, flavour+" "+table+" "+line)
			}
		}
	}
	return out
}

// byChain puts policies first, then rules by the name of their chain. A load may declare chains in
// another order, which changes nothing.
func byChain(a, b string) int {
	chain := func(line string) string {
		if strings.HasPrefix(line, ":") {
			return ""
		}
		return strings.Fields(line)[1]
	}
	return strings.Compare(chain(a), chain(b))
}
