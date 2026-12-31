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
	var out []Verdict
	for _, p := range n.Pods {
		v := Verdict{Pod: p.Namespace + "/" + p.Name}
		reasons, err := podReasons(ctx, r, l, p)
		if err != nil {
			return nil, fmt.Errorf("check pod %s: %w", v.Pod, err)
		}
		v.Reasons = reasons
		out = append(out, v)
	}
	return out, nil
}

func podReasons(ctx context.Context, r run.Runner, l node.Layout, p node.Pod) ([]string, error) {
	var reasons []string
	if p.HostNetwork {
		reasons = append(reasons, "it shares the host's network")
	} else {
		more, err := networkReasons(ctx, r, p.NetNS)
		if err != nil {
			return nil, err
		}
		reasons = append(reasons, more...)
	}
	for _, c := range p.Containers {
		more, err := containerReasons(l, c, p.Containers[0].Pid)
		if err != nil {
			return nil, fmt.Errorf("container %s: %w", c.ID, err)
		}
		reasons = append(reasons, more...)
	}
	more, err := processReasons(ctx, l, p)
	return append(reasons, more...), err
}

// networkReasons looks at the pod's sockets and at its own firewall rules.
func networkReasons(ctx context.Context, r run.Runner, netns string) ([]string, error) {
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
	foreign, err := firewall.Foreign(ctx, r, filepath.Base(netns))
	if foreign != "" {
		reasons = append(reasons, foreign)
	}
	if _, saveErr := firewall.Save(ctx, r, filepath.Base(netns)); saveErr != nil {
		reasons = append(reasons, saveErr.Error())
	}
	return reasons, err
}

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
		switch {
		// CRIU 4.3.1 refuses every multipath socket, not only a listening one.
		case f[0] == "mptcp":
			out = append(out, "a multipath TCP socket ("+f[1]+" "+f[4]+") cannot be saved"+
				" (a Go program needs one restart with GODEBUG=multipathtcp=0)")
		case f[1] == "ESTAB" && !scaled:
			out = append(out, "the connection "+f[4]+" > "+f[5]+" has no window scale, and could come back crawling")
		}
	}
	return out, nil
}

// containerReasons looks at one container's config.json and at what it has mounted.
// sandbox is the process whose namespaces the pod shares.
func containerReasons(l node.Layout, c node.Container, sandbox int) ([]string, error) {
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
	reasons, err := specReasons(name, data, apparmor, sandbox)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", config, err)
	}
	if c.Kind == "container" && (c.Stdout == "" || c.Stderr == "") {
		reasons = append(reasons, name+": the pipes for its output were not found, so its log would end")
	}
	mounts := l.Path(fmt.Sprintf("/proc/%d/mountinfo", c.Pid))
	data, err = os.ReadFile(mounts)
	if err != nil {
		return nil, err
	}
	list, err := node.ParseMountinfo(data)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", mounts, err)
	}
	for _, m := range list {
		switch {
		case remote(m.Type):
			reasons = append(reasons, name+" mounts a "+m.Type+" volume at "+m.Target)
		case strings.HasPrefix(m.Source, "/dev/rbd"):
			reasons = append(reasons, name+" mounts the network disk "+m.Source+" at "+m.Target)
		case strings.HasSuffix(m.Source, "//deleted") || strings.HasSuffix(m.Root, "//deleted"):
			reasons = append(reasons, name+" mounts a deleted file at "+m.Target+", which cannot be mounted again")
		}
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

// remote reports whether a file system is served over a network or by a program.
func remote(kind string) bool {
	return slices.Contains([]string{"nfs", "nfs4", "cifs", "smb3", "ceph", "9p", "fuse", "fuseblk"}, kind) ||
		strings.HasPrefix(kind, "fuse.")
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
	for _, ns := range s.Linux.Namespaces {
		if ns.Type == "user" {
			out = append(out, name+" has its own user namespace, which is not tested")
		}
		// "kubectl debug --target" does this. Only the sandbox's namespaces are there again in time.
		if strings.HasPrefix(ns.Path, "/proc/") && !strings.HasPrefix(ns.Path, fmt.Sprintf("/proc/%d/ns/", sandbox)) {
			out = append(out, name+" uses the "+ns.Type+" namespace of another container")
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
