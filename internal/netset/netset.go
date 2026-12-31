// Package netset reads and writes the kernel settings of one pod's network, as they look from inside.
// Why: a container that prepares a pod sets some of them, net.core.somaxconn for a database or
// net.ipv4.ip_forward for a VPN. Then it ends, and does not run again after a swap.
// If it were wrong, the pod would run on with other settings than before, and nobody would hear of it.
package netset

import (
	"context"
	"fmt"
	"maps"
	"slices"
	"strings"

	"github.com/abd-ulbasit/kernel-swap/internal/run"
)

const root = "/proc/sys/"

// find lists what can be written, of these folders only. Those of each interface are left out: a
// new network has its values from the machine, and they depend on when it was made.
// stable_secret cannot be read before it was set.
var find = []string{"find", root + "net/core", root + "net/unix", root + "net/ipv4", root + "net/ipv4/conf/all", root + "net/ipv6/conf/all",
	"-maxdepth", "1", "-type", "f", "-perm", "-200", "!", "-name", "stable_secret", "-exec", "grep", "-H", "", "{}", "+"}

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

// Write gives the network the wanted settings, and touches only those that differ. One that this
// kernel does not have is left out: nothing on it could read the value.
func Write(ctx context.Context, r run.Runner, netns string, want map[string]string) error {
	now, err := Read(ctx, r, netns)
	if err != nil {
		return err
	}
	var changes []string
	for _, name := range slices.Sorted(maps.Keys(want)) {
		if value, ok := now[name]; ok && value != want[name] {
			changes = append(changes, name+"="+want[name])
		}
	}
	if len(changes) == 0 {
		return nil
	}
	_, err = r.Run(ctx, nil, "nsenter", append([]string{"--net=" + netns, "sysctl", "-qw"}, changes...)...)
	return err
}
