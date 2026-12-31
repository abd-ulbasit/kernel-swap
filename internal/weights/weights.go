// Package weights puts the CPU weight of every pod slice right before anything is saved.
// Kubernetes leaves them at 100 after a plain reboot (kubernetes issue 144927), and then throws
// pods out at the next k3s start. A swap would carry the wrong values over and hit that.
// If it were wrong, a pod would get too much or too little CPU, or would be thrown out.
package weights

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/abd-ulbasit/kernel-swap/internal/node"
	"github.com/abd-ulbasit/kernel-swap/internal/run"
	"github.com/abd-ulbasit/kernel-swap/internal/units"
)

// Want is the weight of a pod whose containers ask for these CPU shares. 2 means "no request".
// This is the kubelet's formula for pod slices, as a fresh k3s node shows it: 102 shares give 4.
// runc gives 17 for the same shares on container scopes. Only the pod slices are ours to fix.
func Want(shares []uint64) uint64 {
	total := uint64(0)
	for _, s := range shares {
		if s > 2 {
			total += s
		}
	}
	total = min(max(total, 2), 262144)
	return 1 + (total-2)*9999/262142
}

// Fix sets the weight of every pod slice through systemd, also where the file is right already: only
// what systemd knows lasts. It returns one line per file that was wrong. It goes on after an
// error, and returns them all.
func Fix(ctx context.Context, r run.Runner, l node.Layout, n node.Node) ([]string, error) {
	var changes []string
	var errs []error
	for _, p := range n.Pods {
		line, err := fixPod(ctx, r, l, p)
		if err != nil {
			errs = append(errs, fmt.Errorf("set CPU weight of pod %s/%s: %w", p.Namespace, p.Name, err))
		}
		if line != "" {
			changes = append(changes, line)
		}
	}
	return changes, errors.Join(errs...)
}

func fixPod(ctx context.Context, r run.Runner, l node.Layout, p node.Pod) (string, error) {
	var shares []uint64
	slice := ""
	for _, c := range p.Containers {
		s, err := cpuShares(c.Bundle)
		if err != nil {
			return "", err
		}
		shares = append(shares, s)
		if dir := filepath.Dir(c.Cgroup); slice == "" {
			slice = dir
		} else if dir != slice {
			return "", fmt.Errorf("its containers are below %q and %q", slice, dir)
		}
	}
	if !strings.Contains(filepath.Base(slice), "-pod") {
		return "", fmt.Errorf("%q is not a pod slice", slice)
	}
	file := l.Path(filepath.Join("/sys/fs/cgroup", slice, "cpu.weight"))
	data, err := os.ReadFile(file)
	if err != nil {
		return "", err
	}
	old, want := strings.TrimSpace(string(data)), strconv.FormatUint(Want(shares), 10)
	if err := units.Set(ctx, r, filepath.Base(slice), map[string]string{"cpu.weight": want}); err != nil {
		return "", err
	}
	if old == want {
		return "", nil
	}
	return fmt.Sprintf("%s/%s: cpu.weight %s -> %s", p.Namespace, p.Name, old, want), nil
}

func cpuShares(bundle string) (uint64, error) {
	file := filepath.Join(bundle, "config.json")
	data, err := os.ReadFile(file)
	if err != nil {
		return 0, err
	}
	var spec struct {
		Linux struct {
			Resources struct{ CPU struct{ Shares uint64 } }
		}
	}
	if err := json.Unmarshal(data, &spec); err != nil {
		return 0, fmt.Errorf("%s: %w", file, err)
	}
	return spec.Linux.Resources.CPU.Shares, nil
}
