package facts

import (
	"fmt"
	"maps"
	"slices"
)

// add is the only way a fact gets in. A second line for one key would hide the first.
func add(out map[string]string, key, value string) error {
	if _, ok := out[key]; ok {
		return fmt.Errorf("fact %s is there twice", key)
	}
	out[key] = value
	return nil
}

// addAll adds every line below prefix, in a fixed order so that an error names the same key each time.
func addAll(out map[string]string, prefix string, lines map[string]string) error {
	for _, key := range slices.Sorted(maps.Keys(lines)) {
		if err := add(out, prefix+key, lines[key]); err != nil {
			return err
		}
	}
	return nil
}
