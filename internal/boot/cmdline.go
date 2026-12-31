// Package boot loads the second kernel, builds its command line and writes the two boot units.
// The one-time ID on that command line is the only thing that allows a restore.
// If it were wrong, an old image could be restored after a normal boot, a panic could leave the
// machine hanging, or k3s could start before the pods are back.
package boot

import (
	"fmt"
	"strings"
)

const (
	idParam = "kernelswap.id"
	// limit is what every kernel takes: some x86 kernels hold 2048 bytes with the closing zero.
	// A longer line would be cut, and our words are at the end.
	limit = 2047
)

// Cmdline is the command line for the second kernel, made from the running one.
func Cmdline(current, id string) (string, error) {
	if !validID(id) {
		return "", fmt.Errorf("build kernel command line: ID %q is not 32 hex characters", id)
	}
	words, err := split(current)
	if err != nil {
		return "", fmt.Errorf("build kernel command line from %q: %w", current, err)
	}
	var kept, forInit []string
	for i, w := range words {
		if unquote(w) == "--" { // the rest belongs to init, not to the kernel
			forInit = words[i:]
			break
		}
		if name, _ := param(w); name != "panic" {
			kept = append(kept, w)
		}
	}
	kept = append(without(kept, "BOOT_IMAGE", idParam), idParam+"="+id, "panic=10")
	line := strings.Join(append(kept, without(forInit, "BOOT_IMAGE", idParam)...), " ")
	if len(line) > limit {
		return "", fmt.Errorf("build kernel command line: %d bytes, the limit is %d", len(line), limit)
	}
	return line, nil
}

// ID is the one-time ID on a kernel command line, "" if there is none. The last one wins.
func ID(cmdline string) string {
	words, _ := split(cmdline) // a broken line still shows the words before the break
	id := ""
	for _, w := range words {
		if unquote(w) == "--" {
			break
		}
		if name, value := param(w); name == idParam {
			id = value
		}
	}
	return id
}

// split cuts a command line into words the way the kernel does: at white space outside double quotes.
func split(s string) ([]string, error) {
	var words []string
	start, quoted := -1, false
	for i := 0; i < len(s); i++ {
		switch c := s[i]; {
		case c == 0:
			return words, fmt.Errorf("zero byte at position %d", i)
		case !quoted && strings.IndexByte(" \t\n\v\f\r", c) >= 0:
			if start >= 0 {
				words = append(words, s[start:i])
				start = -1
			}
			continue
		case c == '"':
			quoted = !quoted
		}
		if start < 0 {
			start = i
		}
	}
	if start >= 0 {
		words = append(words, s[start:])
	}
	if quoted {
		// Anything added after an open quote would become part of that value.
		return words, fmt.Errorf("a quote is not closed")
	}
	return words, nil
}

func unquote(s string) string { return strings.Trim(s, `"`) }

// param reads a word as name=value. The kernel allows quotes around the word or around the value.
func param(word string) (name, value string) {
	name, value, _ = strings.Cut(strings.TrimPrefix(word, `"`), "=")
	return unquote(name), unquote(value)
}

func without(words []string, names ...string) []string {
	var out []string
next:
	for _, w := range words {
		name, _ := param(w)
		for _, n := range names {
			if name == n {
				continue next
			}
		}
		out = append(out, w)
	}
	return out
}

func validID(id string) bool {
	return len(id) == 32 && strings.Trim(id, "0123456789abcdef") == ""
}
