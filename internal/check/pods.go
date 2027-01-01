// Package check says, before anything is frozen, which pods will survive a swap and whether one can start.
// It exists so that nothing is touched when something cannot be saved. If it were wrong, a pod it passed
// would fail to save or come back broken, so anything it cannot look at is an error, never a pass.
package check

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"

	"github.com/abd-ulbasit/kernel-swap/internal/firewall"
	"github.com/abd-ulbasit/kernel-swap/internal/node"
	"github.com/abd-ulbasit/kernel-swap/internal/run"
)

// Verdict is one pod. No reasons: it will survive.
type Verdict struct {
	Pod     string
	Reasons []string
}

// Pods judges every pod of the node, in the node's order.
func Pods(ctx context.Context, r run.Runner, l node.Layout, n node.Node) ([]Verdict, error) {
	h, err := readHostMounts(r, l, n)
	if err != nil {
		return nil, fmt.Errorf("check pods: read the machine's mounts: %w", err)
	}
	var out []Verdict
	for _, p := range n.Pods {
		v := Verdict{Pod: p.Namespace + "/" + p.Name}
		reasons, err := podReasons(ctx, r, h, l, n, p)
		if err != nil {
			return nil, fmt.Errorf("check pod %s: %w", v.Pod, err)
		}
		v.Reasons = reasons
		out = append(out, v)
	}
	return out, nil
}

func podReasons(ctx context.Context, r run.Runner, h *hostMounts, l node.Layout, n node.Node, p node.Pod) ([]string, error) {
	var reasons []string
	if p.HostNetwork {
		reasons = append(reasons, "it shares the host's network")
	} else {
		more, err := networkReasons(ctx, r, l, p.NetNS)
		if err != nil {
			return nil, err
		}
		reasons = append(reasons, more...)
		if more, err = unixReasons(ctx, r, l, p); err != nil {
			return nil, err
		}
		reasons = append(reasons, more...)
	}
	for _, c := range p.Containers {
		more, err := containerReasons(ctx, h, l, n, p, c)
		if err != nil {
			return nil, fmt.Errorf("container %s: %w", c.ID, err)
		}
		reasons = append(reasons, more...)
	}
	more, err := memoryReasons(l, p)
	if err != nil {
		return nil, err
	}
	reasons = append(reasons, more...)
	more, err = processReasons(ctx, l, p)
	return append(reasons, more...), err
}

// networkReasons looks at the pod's sockets and at its own firewall rules.
func networkReasons(ctx context.Context, r run.Runner, l node.Layout, netns string) ([]string, error) {
	data, err := r.Run(ctx, nil, "nsenter", "--net="+netns, "ss", "-H", "-O", "-t", "-a", "-n", "-i", "-M")
	if err != nil {
		return nil, err
	}
	reasons, err := socketReasons(data)
	if err != nil {
		return nil, err
	}
	more, err := interfaceReasons(ctx, r, netns)
	if err != nil {
		return nil, err
	}
	reasons = append(reasons, more...)
	if more, err = routingReasons(ctx, r, l, netns); err != nil {
		return nil, err
	}
	reasons = append(reasons, more...)
	foreign, err := firewall.Foreign(ctx, r, filepath.Base(netns))
	if foreign != "" {
		reasons = append(reasons, foreign)
	}
	if _, saveErr := firewall.Save(ctx, r, filepath.Base(netns)); saveErr != nil {
		reasons = append(reasons, saveErr.Error())
	}
	return reasons, err
}

// containerReasons looks at one container: its config.json, what it has mounted, its open logs,
// and whether it is paused.
func containerReasons(ctx context.Context, h *hostMounts, l node.Layout, n node.Node, p node.Pod, c node.Container) ([]string, error) {
	name := "container " + c.Name
	if c.Kind == "sandbox" {
		name = "the sandbox"
	}
	config := filepath.Join(c.Bundle, "config.json")
	data, err := os.ReadFile(config)
	if err != nil {
		return nil, err
	}
	apparmor, err := apparmorActive(l)
	if err != nil {
		return nil, err
	}
	reasons, err := specReasons(name, data, apparmor, p.Containers[0].Pid)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", config, err)
	}
	if c.Kind == "container" && (c.Stdout == "" || c.Stderr == "") {
		reasons = append(reasons, name+": the pipes for its output were not found, so its log would end")
	}
	// Only that group would be kept asleep after the jump, while the others run too early.
	if own := path.Base(c.Cgroup); !strings.Contains(own, c.ID) {
		reasons = append(reasons, name+": its first process is in a control group of its own, "+own)
	}
	more, err := volumeReasons(ctx, h, l, n, p, c)
	if err != nil {
		return nil, err
	}
	logs, err := openLogs(h, l, c)
	if err != nil {
		return nil, err
	}
	paused, err := pausedReasons(l, c)
	if err != nil {
		return nil, err
	}
	for _, why := range slices.Concat(more, logs, paused) {
		reasons = append(reasons, name+": "+why)
	}
	return reasons, nil
}

// apparmorActive reports whether the kernel enforces AppArmor profiles.
func apparmorActive(l node.Layout) (bool, error) {
	data, err := os.ReadFile(l.Path("/sys/module/apparmor/parameters/enabled"))
	if errors.Is(err, fs.ErrNotExist) {
		return false, nil
	}
	return strings.TrimSpace(string(data)) == "Y", err
}

type device struct {
	Allow        bool
	Path, Type   string
	Access       string
	Major, Minor *int64
}

type spec struct {
	Process struct {
		ApparmorProfile string
		Terminal        bool
	}
	Annotations map[string]string
	Linux       struct {
		Namespaces []struct{ Type, Path string }
		Devices    []device
		Resources  struct{ Devices []device }
	}
}

// specReasons reads what a config.json asks for that a swap cannot bring back.
func specReasons(name string, data []byte, apparmor bool, sandbox int) ([]string, error) {
	var s spec
	if err := json.Unmarshal(data, &s); err != nil {
		return nil, err
	}
	var out []string
	if profile := s.Process.ApparmorProfile; apparmor && profile != "" && profile != "unconfined" {
		out = append(out, name+" runs under the AppArmor profile "+profile+", which is not tested")
	}
	if s.Process.Terminal {
		out = append(out, name+" has a terminal (tty: true), which is not tested")
	}
	for _, d := range s.Linux.Devices {
		// A usual name with another number is another device.
		if !usualPath(d.Path) || d.Major != nil && !usualRule(d) {
			out = append(out, name+" has the host's device "+d.Path)
		}
	}
	for _, d := range s.Linux.Resources.Devices {
		// Any access counts, one letter too: "m" makes the device file that is then used.
		if d.Allow && !usualRule(d) {
			out = append(out, name+" may use "+ruleName(d))
		}
	}
	own := map[string]bool{}
	for _, ns := range s.Linux.Namespaces {
		own[ns.Type] = true
		if ns.Type == "pid" && ns.Path != "" {
			out = append(out, name+" shares its processes with other containers (shareProcessNamespace or hostPID), which is not tested")
			continue
		}
		if ns.Type == "user" {
			out = append(out, name+" has its own user namespace, which is not tested")
		}
		// "kubectl debug --target" does this. Only the sandbox's namespaces are there again in time.
		if strings.HasPrefix(ns.Path, "/proc/") && !strings.HasPrefix(ns.Path, fmt.Sprintf("/proc/%d/ns/", sandbox)) {
			out = append(out, name+" uses the "+ns.Type+" namespace of another container")
		}
	}
	// A program there sees the machine's own processes, and those are not saved.
	for kind, field := range map[string]string{"pid": "hostPID", "ipc": "hostIPC"} {
		if !own[kind] {
			out = append(out, name+" uses the "+kind+" namespace of the machine ("+field+")")
		}
	}
	for key := range s.Annotations {
		if strings.Contains(strings.ToLower(key), "nvidia") || strings.HasPrefix(key, "cdi.k8s.io/") {
			out = append(out, name+" has the device annotation "+key)
		}
	}
	slices.Sort(out)
	return out, nil
}

func usualPath(path string) bool {
	if rest, ok := strings.CutPrefix(path, "/dev/pts/"); ok {
		return !strings.Contains(rest, "/")
	}
	return slices.Contains([]string{"/dev/null", "/dev/zero", "/dev/full", "/dev/random", "/dev/urandom",
		"/dev/tty", "/dev/console", "/dev/pts", "/dev/ptmx"}, path)
}

// usualRule knows the usual character devices by their numbers: null, zero, full, random,
// urandom, tty, console, ptmx, and every pts.
func usualRule(d device) bool {
	if d.Type != "c" || d.Major == nil {
		return false
	}
	if *d.Major == 136 {
		return true
	}
	if d.Minor == nil {
		return false
	}
	usual := [][2]int64{{1, 3}, {1, 5}, {1, 7}, {1, 8}, {1, 9}, {5, 0}, {5, 1}, {5, 2}}
	return slices.Contains(usual, [2]int64{*d.Major, *d.Minor})
}

func ruleName(d device) string {
	if d.Major == nil && d.Minor == nil && (d.Type == "" || d.Type == "a") {
		return "every device of the host"
	}
	number := func(n *int64) string {
		if n == nil {
			return "*"
		}
		return fmt.Sprint(*n)
	}
	return "the host's device " + d.Type + " " + number(d.Major) + ":" + number(d.Minor)
}
