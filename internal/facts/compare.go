package facts

import (
	"maps"
	"slices"
)

// missing stands for a line that one side does not have. An empty value is a value.
const missing = "(missing)"

// Compare lists every line that differs, sorted by key.
func Compare(before, after Facts) []Change {
	all := maps.Clone(before)
	if all == nil {
		all = Facts{}
	}
	maps.Copy(all, after)
	var out []Change
	for _, key := range slices.Sorted(maps.Keys(all)) {
		b, inBefore := before[key]
		a, inAfter := after[key]
		if inBefore && inAfter && a == b {
			continue
		}
		if !inBefore {
			b = missing
		}
		if !inAfter {
			a = missing
		}
		out = append(out, Change{key, b, a})
	}
	return out
}
