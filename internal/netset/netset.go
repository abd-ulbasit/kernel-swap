// Package netset reads and writes the kernel settings of one pod's network, as they look from inside.
// Why: a container that prepares a pod sets some of them, net.core.somaxconn for a database or
// net.ipv4.ip_forward for a VPN. Then it ends, and does not run again after a swap.
// If it were wrong, the pod would run on with other settings than before, and nobody would hear of it.
package netset

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"slices"
	"strings"

	"github.com/abd-ulbasit/kernel-swap/internal/run"
)

const root = "/proc/sys/"

// find lists everything that can be read and written. A machine without IPv6 has no folder for it,
// so none is named here. stable_secret cannot be read before it was set.
var find = []string{"find", root + "net", "-type", "f", "-perm", "-600", "!", "-name", "stable_secret", "-exec", "grep", "-H", "", "{}", "+"}

// Read gives the settings of the network by name, such as net.core.somaxconn. netns is its file.
func Read(ctx context.Context, r run.Runner, netns string) (map[string]string, error) {
	data, err := r.Run(ctx, nil, "nsenter", append([]string{"--net=" + netns}, find...)...)
	if err != nil {
		return nil, err
	}
	out, err := parse(string(data))
	if err != nil {
		return nil, fmt.Errorf("settings of the network %s: %w", netns, err)
	}
	return out, nil
}

// parse reads lines such as "/proc/sys/net/ipv4/tcp_rmem:4096	131072	6291456".
func parse(text string) (map[string]string, error) {
	out := map[string]string{}
	for line := range strings.Lines(text) {
		file, value, ok := strings.Cut(line, ":")
		name, below := strings.CutPrefix(file, root)
		if !ok || !below || strings.Contains(name, ".") {
			return nil, fmt.Errorf("not a setting: %q", line)
		}
		out[strings.ReplaceAll(name, "/", ".")] = strings.Join(strings.Fields(value), " ")
	}
	if len(out) == 0 {
		return nil, fmt.Errorf("none were found")
	}
	return out, nil
}

// tries is how often Write goes through the settings.
const tries = 3

// Write gives the network the wanted settings, and touches only those that differ. One that this
// kernel does not have is left out: nothing on it could read the value.
//
// It looks again and repeats what still differs, because the order matters and is not written down
// anywhere: a port range from 1000 is refused as long as the ports below 1024 are protected, and
// net.ipv4.ip_forward sets accept_redirects back.
func Write(ctx context.Context, r run.Runner, netns string, want map[string]string) error {
	refused := errors.New("the kernel took it and shows another value")
	for i := 0; ; i++ {
		now, err := Read(ctx, r, netns)
		if err != nil {
			return err
		}
		changes := differ(now, want)
		switch {
		case len(changes) == 0:
			return nil
		case i == tries:
			first, _, _ := strings.Cut(changes[0], "=") // without the value: one of them is a secret key
			return fmt.Errorf("the network %s does not get %d old settings back, such as %s: %w", netns, len(changes), first, refused)
		}
		if _, err := r.Run(ctx, nil, "nsenter", append([]string{"--net=" + netns, "sysctl", "-qw"}, changes...)...); err != nil {
			refused = err
		}
	}
}

// differ gives "name=value" for each setting that has another value now.
func differ(now, want map[string]string) []string {
	var out []string
	for _, name := range slices.Sorted(maps.Keys(want)) {
		if value, ok := now[name]; ok && value != want[name] {
			out = append(out, name+"="+want[name])
		}
	}
	return out
}
