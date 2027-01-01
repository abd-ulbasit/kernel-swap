package check

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"

	"github.com/abd-ulbasit/kernel-swap/internal/node"
	"github.com/abd-ulbasit/kernel-swap/internal/run"
)

// socketReasons reads "ss -t -M" output: netid, state, queues, local, peer, details.
func socketReasons(data []byte) ([]string, error) {
	var out []string
	for _, line := range strings.Split(string(data), "\n") {
		f := strings.Fields(line)
		if len(f) == 0 {
			continue
		}
		// Anything else means ss printed another shape, and a socket could be missed.
		if len(f) < 6 || f[0] != "tcp" && f[0] != "mptcp" {
			return nil, fmt.Errorf("not a socket line of ss -t -M: %q", line)
		}
		scaled := slices.ContainsFunc(f[6:], func(d string) bool { return strings.HasPrefix(d, "wscale:") })
		helped := slices.IndexFunc(f[6:], func(d string) bool { return strings.HasPrefix(d, "tcp-ulp-") })
		switch {
		// CRIU 4.3.1 refuses every multipath socket, not only a listening one.
		case f[0] == "mptcp":
			out = append(out, "a multipath TCP socket ("+f[1]+" "+f[4]+") cannot be saved"+
				" (a Go program needs one restart with GODEBUG=multipathtcp=0)")
		case f[1] == "ESTAB" && !scaled:
			out = append(out, "the connection "+f[4]+" > "+f[5]+" has no window scale, and could come back crawling")
		// Such as tcp-ulp-tls, where the kernel encrypts. CRIU 4.3.1 does not know of it.
		case helped >= 0:
			out = append(out, "the connection "+f[4]+" > "+f[5]+" leaves work to the kernel ("+f[6+helped]+"), which would be lost")
		}
	}
	return out, nil
}

// unixReasons finds connections by unix socket that leave their container: to another one of the pod,
// or to a program of the machine. CRIU saves one container at a time, and refuses a socket whose other
// end it does not see.
func unixReasons(ctx context.Context, r run.Runner, l node.Layout, p node.Pod) ([]string, error) {
	stayed, err := lasting(ctx, func() (map[unixPair]string, error) { return unixLeaving(ctx, r, l, p) })
	return slices.Compact(slices.Sorted(maps.Values(stayed))), err
}

// unixLeaving looks once. ss comes first and the open files later, so a connection that is closed in
// between has one end without an owner.
func unixLeaving(ctx context.Context, r run.Runner, l node.Layout, p node.Pod) (map[unixPair]string, error) {
	data, err := r.Run(ctx, nil, "nsenter", "--net="+p.NetNS, "ss", "-H", "-O", "-x", "-a", "-n")
	if err != nil {
		return nil, err
	}
	pairs, err := unixPairs(data)
	if err != nil || len(pairs) == 0 {
		return nil, err
	}
	owner, err := socketOwners(l, p)
	if err != nil {
		return nil, err
	}
	out := map[unixPair]string{}
	for _, pair := range pairs {
		name, other := owner[pair.own], owner[pair.peer]
		if name == "" || name == other { // no name: closed since, or it is not of this pod
			continue
		}
		if other == "" {
			other = "a program outside the pod"
		} else if name > other { // both ends are in the list
			continue
		}
		out[pair] = name + " is connected to " + other + " by a unix socket, which cannot be saved"
	}
	return out, nil
}

type unixPair struct{ own, peer string }

// unixPairs reads "ss -x" lines: kind, state, queues, a path or *, number, a path or *, number.
// The numbers of the two ends are what counts. A path can hold spaces.
func unixPairs(data []byte) ([]unixPair, error) {
	var out []unixPair
	for line := range strings.Lines(string(data)) {
		f := strings.Fields(line)
		if len(f) == 0 {
			continue
		}
		var numbers []string
		for _, word := range f[min(4, len(f)):] {
			if _, err := strconv.ParseUint(word, 10, 64); err == nil {
				numbers = append(numbers, word)
			}
		}
		if len(f) < 8 || !strings.HasPrefix(f[0], "u_") || len(numbers) < 2 || numbers[len(numbers)-1] != f[len(f)-1] {
			return nil, fmt.Errorf("not a socket line of ss -x: %q", line)
		}
		if peer := numbers[len(numbers)-1]; peer != "0" {
			out = append(out, unixPair{numbers[len(numbers)-2], peer})
		}
	}
	return out, nil
}

// socketOwners gives the container of each socket that a process of the pod has open, by its number.
func socketOwners(l node.Layout, p node.Pod) (map[string]string, error) {
	pids, err := podPids(l, p)
	if err != nil {
		return nil, err
	}
	out := map[string]string{}
	for pid, name := range pids {
		targets, err := openFiles(l, pid)
		if err != nil && !gone(l, pid, err) {
			return nil, err
		}
		for _, target := range targets {
			if number, ok := strings.CutPrefix(target, "socket:["); ok {
				out[strings.TrimSuffix(number, "]")] = name
			}
		}
	}
	return out, nil
}

// openFiles lists what the process has open, as the links in its fd folder name it.
func openFiles(l node.Layout, pid int) ([]string, error) {
	dir := l.Path(fmt.Sprintf("/proc/%d/fd", pid))
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil, err
	}
	var out []string
	for _, e := range entries {
		target, err := os.Readlink(filepath.Join(dir, e.Name()))
		if errors.Is(err, fs.ErrNotExist) {
			continue // closed since the list was read
		}
		if err != nil {
			return nil, err
		}
		out = append(out, target)
	}
	return out, nil
}
