package facts

import (
	"encoding/json"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"

	"github.com/abd-ulbasit/kernel-swap/internal/netset"
	"github.com/abd-ulbasit/kernel-swap/internal/node"
)

// sysctlName keeps a name from leaving /proc/sys or looking like a flag.
var sysctlName = regexp.MustCompile(`^[a-z][A-Za-z0-9_./-]*$`)

// sysctls reads the settings inside the pod: all of its network, and of the others those it asks for.
func (t taker) sysctls(out Facts, prefix string, p node.Pod) error {
	if !p.HostNetwork {
		values, err := netset.Read(t.ctx, t.r, p.NetNS)
		if err == nil {
			err = addAll(out, prefix+"sysctl/", values)
		}
		if err != nil {
			return err
		}
	}
	names, err := asked(p)
	if err != nil {
		return err
	}
	names = slices.DeleteFunc(names, func(n string) bool { return strings.HasPrefix(n, "net.") || strings.HasPrefix(n, "net/") })
	if len(names) == 0 {
		return nil
	}
	args := []string{fmt.Sprintf("--ipc=/proc/%d/ns/ipc", p.Containers[0].Pid), "cat"}
	for _, name := range names {
		if !strings.Contains(name, "/") {
			name = strings.ReplaceAll(name, ".", "/")
		}
		args = append(args, "/proc/sys/"+name)
	}
	data, err := t.r.Run(t.ctx, nil, "nsenter", args...)
	if err != nil {
		return err
	}
	values := strings.Split(strings.TrimSuffix(string(data), "\n"), "\n")
	if len(values) != len(names) {
		return fmt.Errorf("read %d sysctls, got %d lines", len(names), len(values))
	}
	for i, name := range names {
		if err := add(out, prefix+"sysctl/"+name, strings.Join(strings.Fields(values[i]), " ")); err != nil {
			return err
		}
	}
	return nil
}

// asked lists the linux.sysctl names in the config.json of the pod's containers.
func asked(p node.Pod) ([]string, error) {
	names := map[string]bool{}
	for _, c := range p.Containers {
		file := filepath.Join(c.Bundle, "config.json")
		data, err := os.ReadFile(file)
		if err != nil {
			return nil, err
		}
		var config struct {
			Linux struct{ Sysctl map[string]string }
		}
		if err := json.Unmarshal(data, &config); err != nil {
			return nil, fmt.Errorf("%s: %w", file, err)
		}
		for name := range config.Linux.Sysctl {
			if !sysctlName.MatchString(name) || strings.Contains(name, "..") {
				return nil, fmt.Errorf("%s: %q is not a sysctl name", file, name)
			}
			names[name] = true
		}
	}
	return slices.Sorted(maps.Keys(names)), nil
}
