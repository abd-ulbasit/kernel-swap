package check

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	"github.com/abd-ulbasit/kernel-swap/internal/node"
	"github.com/abd-ulbasit/kernel-swap/internal/run"
)

func hostReasons(l node.Layout) []string {
	var out []string
	why, err := selinuxReason(l)
	if err != nil {
		why = fmt.Sprintf("cannot tell whether SELinux is enforcing: %v", err)
	}
	if why != "" {
		out = append(out, why)
	}
	if _, err := os.Stat(l.Path("/sys/fs/cgroup/cgroup.controllers")); err != nil {
		out = append(out, fmt.Sprintf("the machine uses cgroup v1, or cgroup v2 cannot be seen: %v", err))
	}
	return out
}

// selinuxReason looks at now and at the next boot: "setenforce 0" lasts only until then, and the pods
// would come back under rules that nobody tested. The next boot decides as this one did: first the
// kernel's command line, which stays the same, then the file.
func selinuxReason(l node.Layout) (string, error) {
	enforce, err := os.ReadFile(l.Path("/sys/fs/selinux/enforce"))
	if err != nil && !errors.Is(err, fs.ErrNotExist) { // not there: no SELinux in this kernel
		return "", err
	}
	if strings.TrimSpace(string(enforce)) == "1" {
		return "SELinux is in enforcing mode", nil
	}
	line, err := os.ReadFile(l.Path("/proc/cmdline"))
	if err != nil {
		return "", err
	}
	said := map[string]string{}
	for _, word := range strings.Fields(string(line)) {
		name, value, _ := strings.Cut(word, "=")
		said[name] = value
	}
	if said["selinux"] == "0" || said["enforcing"] == "0" {
		return "", nil
	}
	if said["enforcing"] != "" {
		return "the kernel's command line says enforcing=" + said["enforcing"] + ": the next boot would turn SELinux on", nil
	}
	config, err := os.ReadFile(l.Path("/etc/selinux/config"))
	if errors.Is(err, fs.ErrNotExist) {
		return "", nil
	}
	for text := range strings.Lines(string(config)) {
		if name, value, ok := strings.Cut(text, "="); ok && strings.TrimSpace(name) == "SELINUX" &&
			strings.EqualFold(strings.TrimSpace(value), "enforcing") {
			return "/etc/selinux/config says SELINUX=enforcing: the next boot would turn it on", nil
		}
	}
	return "", err
}

// ownTools are the two programs of k3s that are started here. A k3s without its own containerd has none.
func ownTools(l node.Layout) []string {
	var out []string
	for _, name := range []string{"runc", "containerd-shim-runc-v2"} {
		if !anyFile(l.Bin(), []string{name}) {
			out = append(out, "no program "+filepath.Join(l.Bin(), name)+": only the containerd that comes with k3s is known here")
		}
	}
	return out
}

// limitReasons finds limits on the traffic of a pod, as the annotation kubernetes.io/egress-bandwidth
// sets them. They sit on the machine's end of the pod's cable, and nobody would set them again.
func limitReasons(ctx context.Context, r run.Runner) []string {
	data, err := r.Run(ctx, nil, "ip", "-j", "-d", "link", "show")
	if err != nil {
		return []string{err.Error()}
	}
	var links []struct {
		Name   string `json:"ifname"`
		Master string `json:"master"`
		Queue  string `json:"qdisc"`
	}
	if err := json.Unmarshal(data, &links); err != nil {
		return []string{fmt.Sprintf("output of ip link: %v", err)}
	}
	var out []string
	for _, l := range links {
		if l.Master == "cni0" && l.Queue != "noqueue" || strings.HasPrefix(l.Name, "bwp") {
			out = append(out, fmt.Sprintf("the interface %s limits the traffic of a pod (qdisc %s), and would not do so again", l.Name, l.Queue))
		}
	}
	return out
}
