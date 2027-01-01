package firewall

import (
	"maps"
	"slices"
	"strings"
)

// Merge gives own, and behind it what now holds and neither own nor loaded did: rules and policies that
// another program, such as fail2ban, wrote since loaded was loaded. A boot starts many programs at once.
func Merge(own, loaded, now Rules) Rules {
	out, gone := parse(own), parse(loaded)
	for key, table := range parse(now) {
		mine, theirs := out.table(key), gone.table(key)
		known := map[string]int{}
		for _, rule := range slices.Concat(mine.rules, theirs.rules) {
			known[rule]++
		}
		for chain, line := range table.chains {
			isNew := mine.chains[chain] == "" && theirs.chains[chain] == ""
			if isNew || policyOf(line, chain) != policyOf(theirs.chains[chain], chain) {
				mine.chains[chain] = line
			}
		}
		for _, rule := range table.rules {
			if known[rule] > 0 {
				known[rule]--
				continue
			}
			mine.rules = append(mine.rules, rule)
			if chain := strings.Fields(rule)[1]; mine.chains[chain] == "" { // a load needs it declared
				mine.chains[chain] = ":" + chain + " " + policy(chain) + " [0:0]"
			}
		}
	}
	return out.text()
}

// policyOf reads ":INPUT DROP [0:0]". Without a line the chain has what the kernel gives it.
func policyOf(line, chain string) string {
	if f := strings.Fields(line); len(f) > 1 {
		return f[1]
	}
	return policy(chain)
}

// policy is ACCEPT for the chains that the kernel has by itself. Others have none.
func policy(chain string) string {
	if slices.Contains([]string{"PREROUTING", "INPUT", "FORWARD", "OUTPUT", "POSTROUTING"}, chain) {
		return "ACCEPT"
	}
	return "-"
}

type tableKey struct{ flavour, name string }

// content is one table: the line that declares each chain, and the rules in their order.
type content struct {
	chains map[string]string
	rules  []string
}

type tableSet map[tableKey]*content

func (t tableSet) table(key tableKey) *content {
	if t[key] == nil {
		t[key] = &content{chains: map[string]string{}}
	}
	return t[key]
}

func parse(rules Rules) tableSet {
	out := tableSet{}
	for flavour, saved := range rules {
		var table *content
		for line := range strings.Lines(saved) {
			line = strings.TrimSuffix(line, "\n")
			name, isTable := strings.CutPrefix(line, "*")
			f := strings.Fields(line)
			switch {
			case isTable:
				table = out.table(tableKey{flavour, name})
			case table == nil || len(f) < 2: // COMMIT
			case strings.HasPrefix(line, ":"):
				table.chains[f[0][1:]] = line
			case strings.HasPrefix(line, "-A "):
				table.rules = append(table.rules, line)
			}
		}
	}
	return out
}

func (t tableSet) text() Rules {
	out := Rules{}
	byName := func(a, b tableKey) int { return strings.Compare(a.name, b.name) }
	for _, key := range slices.SortedFunc(maps.Keys(t), byName) {
		table := t[key]
		if len(table.chains)+len(table.rules) == 0 {
			continue
		}
		lines := []string{"*" + key.name}
		for _, chain := range slices.Sorted(maps.Keys(table.chains)) {
			lines = append(lines, table.chains[chain])
		}
		lines = append(append(lines, table.rules...), "COMMIT", "")
		out[key.flavour] += strings.Join(lines, "\n")
	}
	return out
}
