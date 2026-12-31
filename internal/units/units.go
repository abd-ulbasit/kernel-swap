// Package units sets the limits of a cgroup through systemd, which owns it.
//
// Why: a value written straight into the cgroup file works until the next "systemctl daemon-reload".
// Then systemd puts back what it knows. For a pod that is a CPU weight of 100, and Kubernetes throws
// pods out because of that number at its next start (kubernetes issue 144927).
// If this package were wrong, a pod would run with the wrong share of the CPU or without its limits,
// and it would show only later, after somebody reloaded systemd.
package units

import (
	"context"
	"fmt"
	"maps"
	"slices"
	"strconv"
	"strings"

	"github.com/abd-ulbasit/kernel-swap/internal/run"
)

// names are the systemd names of the cgroup files that hold one number or "max".
var names = map[string]string{
	"cpu.weight": "CPUWeight", "memory.max": "MemoryMax", "memory.high": "MemoryHigh", "memory.low": "MemoryLow",
	"memory.min": "MemoryMin", "memory.swap.max": "MemorySwapMax", "pids.max": "TasksMax",
}

// Set gives a slice or scope the values of its cgroup files, until the next boot, as the kubelet does.
// files is keyed by the name of the file. Files that systemd has no name for are skipped:
// the caller writes those itself, and systemd leaves them alone.
func Set(ctx context.Context, r run.Runner, unit string, files map[string]string) error {
	properties, err := Properties(files)
	if err != nil {
		return fmt.Errorf("limits of %s: %w", unit, err)
	}
	if len(properties) == 0 {
		return nil
	}
	args := append([]string{"set-property", "--runtime", "--", unit}, properties...)
	_, err = r.Run(ctx, nil, "systemctl", args...)
	return err
}

// Properties turns the files into the arguments of "systemctl set-property", in a fixed order.
func Properties(files map[string]string) ([]string, error) {
	var out []string
	for _, file := range slices.Sorted(maps.Keys(files)) {
		value := files[file]
		switch {
		case file == "cpu.max":
			quota, err := cpuQuota(value)
			if err != nil {
				return nil, err
			}
			out = append(out, quota...)
		case file == "cpuset.cpus" && value != "":
			out = append(out, "AllowedCPUs="+value)
		case file == "cpuset.mems" && value != "":
			out = append(out, "AllowedMemoryNodes="+value)
		case names[file] != "":
			if value == "max" {
				value = "infinity"
			} else if _, err := strconv.ParseUint(value, 10, 64); err != nil {
				return nil, fmt.Errorf("%s holds %q, not a number or max", file, value)
			}
			out = append(out, names[file]+"="+value)
		}
	}
	return out, nil
}

// cpuQuota reads "<microseconds or max> <period in microseconds>". systemd wants the share of one
// CPU in percent, with at most two digits after the point, and rounds nothing itself.
func cpuQuota(value string) ([]string, error) {
	f := strings.Fields(value)
	if len(f) != 2 {
		return nil, fmt.Errorf("cpu.max holds %q, not two words", value)
	}
	period, err := strconv.ParseUint(f[1], 10, 32)
	if err != nil || period == 0 {
		return nil, fmt.Errorf("cpu.max holds the period %q", f[1])
	}
	length := fmt.Sprintf("CPUQuotaPeriodSec=%dus", period)
	if f[0] == "max" {
		return []string{"CPUQuota=", length}, nil // empty takes the limit away
	}
	quota, err := strconv.ParseUint(f[0], 10, 48)
	if err != nil {
		return nil, fmt.Errorf("cpu.max holds the quota %q", f[0])
	}
	hundredths := max((quota*10000+period/2)/period, 1)
	return []string{fmt.Sprintf("CPUQuota=%d.%02d%%", hundredths/100, hundredths%100), length}, nil
}
