package restore

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

func TestRestoreSteps(t *testing.T) {
	w := newWorld(t)
	var steps []string
	must(t, Restore(context.Background(), w, w.l, w.p, w.dir, w, func(s string) { steps = append(steps, s) }))
	want := []string{"modules", "settings", "state", "flannel", "mounts", "tmpfs", "binds", "network", "forwarding",
		"iptables", "conntrack", "sandboxes", "pod-settings", "containers", "cgroups", "wake"}
	if !slices.Equal(steps, want) || !slices.Equal(StepNames(), want) {
		t.Fatalf("steps: %q", steps)
	}
	l := w.l.Path
	lines := []string{
		"modprobe -a overlay br_netfilter veth nf_conntrack",
		"tar -C " + l("/run/k3s/containerd") + " -xpf " + w.dir + "/run.tar --numeric-owner --acls --xattrs --xattrs-include=*",
		"tar -C " + l("/run/flannel") + " -xpf " + w.dir + "/flannel.tar --numeric-owner --acls --xattrs --xattrs-include=*",
		"env --chdir=" + l(snapshots) + " mount -t overlay -o relatime,lowerdir=1/fs:2/fs overlay " + l(w.p.Node.Overlays[0].Target),
		"mount -t tmpfs -o nosuid,size=65536k shm " + l(w.p.Node.Shm[0].Target),
		"tar -C " + l(w.p.Node.Shm[0].Target) + " -xpvf " + w.dir + "/shm.0.tar --numeric-owner --acls --xattrs --xattrs-include=*",
		"mount -t tmpfs tmpfs " + l(w.p.Node.Tmpfs[0].Target),
		"tar -C " + l(w.p.Node.Tmpfs[0].Target) + " -xpvf " + w.dir + "/tmpfs.0.tar --numeric-owner --acls --xattrs --xattrs-include=*",
		"mount --bind " + l("/var/lib/data") + " " + l(kubelet+"data"),
		"mount --bind " + l(kubelet+"token/one") + " " + l(kubelet+"subpath"),
		"mount -o remount,bind,ro " + l(kubelet+"subpath"),
		"ip link add cni0 type bridge",
		"ip addr add 10.42.0.1/24 dev cni0",
		"ip link set cni0 address aa:00:00:00:00:01 mtu 1450 up",
		"ip netns add cni-a",
		"ip link add veth11 type veth peer name eth0 netns cni-a",
		"ip link set veth11 address cc:00:00:00:00:11 mtu 1400 master cni0 up",
		"ip link set veth11 type bridge_slave hairpin on",
		"ip -n cni-a link set lo up",
		"ip -n cni-a link set eth0 address bb:00:00:00:00:11 mtu 1400 up",
		"ip -n cni-a addr add 10.42.0.11/24 dev eth0",
		"ip -n cni-a route replace 10.42.0.0/24 dev eth0 proto kernel scope link",
		"ip -n cni-a route replace default via 10.42.0.1 dev eth0",
		"nsenter --net=/run/netns/cni-a sysctl -qw net.core.somaxconn=1024",
		"nsenter --net=/run/netns/cni-a iptables-legacy-restore",
		"nsenter --net=/run/netns/cni-a iptables-nft-restore",
		"nsenter --net=/run/netns/cni-b sysctl -qw net.core.somaxconn=512",
		"sysctl -qw net.ipv4.ip_forward=1",
		"iptables-nft-save",
		"iptables-nft-restore",
		"conntrack -R " + w.dir + "/conntrack",
		"nsenter --net=/run/netns/cni-a conntrack -R " + w.dir + "/conntrack.cni-a",
		"start s1 image=",
		"start c1 image=/images/c1",
	}
	last := -1
	for _, line := range lines {
		i := slices.Index(w.events, line)
		if i < 0 {
			t.Fatalf("no %q in:\n%s", line, strings.Join(w.events, "\n"))
		}
		if i < last {
			t.Errorf("%q is too early", line)
		}
		last = i
	}
	for _, e := range []string{"vm.swappiness", "vm.not_here", "net.ipv4.old", "cni-b conntrack", "kernel_swap_loopback", " nft "} {
		if w.at(e) >= 0 {
			t.Errorf("%q is not needed here", e)
		}
	}
	if w.at("veth12 type bridge_slave") >= 0 {
		t.Error("hairpin on a port that had none")
	}
	for _, s := range []string{"start s1 ", "start s2 "} {
		if w.at(s) > min(w.at("start c1 "), w.at("start c2 ")) {
			t.Error("all sandboxes must start before the containers")
		}
	}
	if got := w.stdin["iptables-nft-restore"]; got != savedIPT {
		t.Errorf("the host got %q", got)
	}
	if got := w.stdin["nsenter --net=/run/netns/cni-a iptables-nft-restore"]; got != podIPT {
		t.Errorf("pod a got %q", got)
	}
	var set []string
	for _, e := range w.events[w.at("start s1 "):w.at("start c1 ")] {
		if strings.Contains(e, " sysctl -qw ") {
			set = append(set, e)
		}
	}
	if !slices.Equal(set, []string{"nsenter --net=/run/netns/cni-a sysctl -qw net.core.somaxconn=1024"}) {
		t.Errorf("runc wrote 77 into the first pod, and then: %q", set)
	}
	for _, sock := range []string{"containerd.sock", "containerd.sock.ttrpc"} {
		if exists(l("/run/k3s/containerd/" + sock)) {
			t.Errorf("%s is left", sock)
		}
	}
	if got := get(l("/proc/sys/vm/max_map_count")); got != "262144" {
		t.Errorf("max_map_count %q", got)
	}
	if got := get(l("/sys/fs/cgroup/kubepods.slice/cpu.weight")); got != "157" {
		t.Errorf("cpu.weight %q", got)
	}
	if get(l("/sys/fs/cgroup/kubepods.slice/p.slice/memory.max")) != "max\n" {
		t.Error("an equal value was written again")
	}
	if !exists(l(kubelet+"data")) || !exists(l(kubelet+"subpath")) {
		t.Error("no mount points")
	}
}

// s1 gets the number that s2 had before: each path must be changed once, from the old numbers.
func TestRestoreRewritesConfigs(t *testing.T) {
	w := newWorld(t)
	must(t, w.restore())
	for _, c := range []struct{ id, pid string }{{"c1", "200"}, {"c2", "300"}} {
		got := get(filepath.Join(w.l.Tasks(), c.id, "config.json"))
		for _, want := range []string{`"/proc/` + c.pid + `/ns/ipc"`, `"/proc/` + c.pid + `/ns/net"`, `"/run/secrets"`} {
			if !strings.Contains(got, want) {
				t.Errorf("%s lacks %s: %s", c.id, want, got)
			}
		}
	}
	got := get(filepath.Join(w.l.Tasks(), "s1", "config.json"))
	for _, want := range []string{"9223372036854775807", `"/var/run/netns/x"`, `"/run/secrets"`} {
		if !strings.Contains(got, want) {
			t.Errorf("s1 lacks %s: %s", want, got)
		}
	}
}

func TestRestoreRefusesUnknownNamespaceOwner(t *testing.T) {
	w := newWorld(t)
	w.p.Node.Pods[0].Containers[0].Pid = 999
	w.p.Node.Pods[0].Containers[0].Kind = "sandbox"
	// The config of c1 is written from the sandbox's number; change the number after that.
	s := &changePid{w}
	if err := Restore(context.Background(), s, w.l, w.p, w.dir, w, func(string) {}); err == nil || !strings.Contains(err.Error(), "999") {
		t.Fatalf("got %v", err)
	}
}

type changePid struct{ *world }

func (c *changePid) Run(ctx context.Context, stdin []byte, name string, args ...string) ([]byte, error) {
	out, err := c.world.Run(ctx, stdin, name, args...)
	if name == "conntrack" {
		c.world.p.Node.Pods[0].Containers[0].Pid = 1
	}
	return out, err
}

func (w *world) clean(t *testing.T, when string) {
	t.Helper()
	if got := get(w.l.Path("/proc/self/mountinfo")); got != rootMount {
		t.Errorf("%s: mounts left:\n%s", when, got)
	}
	for _, path := range []string{"/run/netns/cni-a", "/run/netns/cni-b", "/sys/class/net/cni0", "/run/k3s/containerd", "/run/flannel", "/run/containerd/runc/k8s.io"} {
		if exists(w.l.Path(path)) {
			t.Errorf("%s: %s is left", when, path)
		}
	}
}

// Whatever fails, Abort leaves a machine on which k3s can start, also when it runs twice.
func TestAbortAfterEveryFailure(t *testing.T) {
	full := newWorld(t)
	must(t, full.restore())
	for k := 1; k <= len(full.events); k++ {
		w := newWorld(t)
		w.failAt = k
		err := w.restore()
		again := strings.Contains(full.events[k-1], " sysctl -qw net.core") // the one thing that is tried more than once
		if again && err != nil || !again && !errors.Is(err, boom) {
			t.Errorf("event %d (%s): restore said %v", k, full.events[k-1], err)
		}
		w.failAt = 0
		loaded := slices.Contains(w.events, "iptables-nft-restore")
		for _, when := range []string{"abort", "abort again"} {
			w.events = nil
			if err := w.abort(); err != nil {
				t.Errorf("event %d, %s: %v", k, when, err)
			}
			w.clean(t, full.events[k-1]+", "+when)
			if reset := w.at("iptables-nft -t nat -F") >= 0; reset != loaded {
				t.Errorf("event %d: iptables reset %v, loaded %v", k, reset, loaded)
			}
		}
	}
}

// Only what systemd was told outlives its next reload. The groups above come first, and no group is
// touched before its containers are back in it.
func TestRestoreTellsSystemdTheLimits(t *testing.T) {
	w := newWorld(t)
	must(t, w.restore())
	outer := w.at("systemctl set-property --runtime -- kubepods.slice CPUWeight=157")
	inner := w.at("systemctl set-property --runtime -- p.slice MemoryMax=infinity")
	if last := max(w.at("start c1 "), w.at("start c2 ")); outer < last || inner < outer {
		t.Errorf("containers at %d, outer %d, inner %d:\n%s", last, outer, inner, strings.Join(w.events, "\n"))
	}
	w = newWorld(t)
	w.fail = "systemctl set-property --runtime -- p.slice"
	if err := w.restore(); !errors.Is(err, boom) {
		t.Errorf("got %v", err)
	}
}

func TestRestoreFailsOnMissingCgroup(t *testing.T) {
	w := newWorld(t)
	os.Remove(w.l.Path("/sys/fs/cgroup/kubepods.slice/cpu.weight"))
	if err := w.restore(); err == nil || !strings.Contains(err.Error(), "cpu.weight") {
		t.Fatalf("got %v", err)
	}
}

func TestAbortOrder(t *testing.T) {
	w := newWorld(t)
	must(t, w.restore())
	w.events = nil
	must(t, w.abort())
	l := w.l.Path
	if get(l("/sys/fs/cgroup/kubepods.slice/cgroup.kill")) != "1" {
		t.Error("the processes were not killed")
	}
	var unmounted []string
	for _, e := range w.events {
		if target, ok := strings.CutPrefix(e, "umount -R -l "); ok {
			unmounted = append(unmounted, strings.TrimPrefix(target, w.l.Root))
		}
	}
	n := w.p.Node
	want := []string{kubelet + "subpath", kubelet + "data", n.Tmpfs[0].Target, n.Shm[0].Target, n.Overlays[1].Target, n.Overlays[0].Target}
	if !slices.Equal(unmounted, want) {
		t.Errorf("unmounted %q", unmounted)
	}
	if w.at("pkill") < 0 || w.at("pkill") > w.at("umount") {
		t.Error("shims must be killed before the unmounts")
	}
	for _, e := range []string{"iptables-nft -t nat -F", "iptables-nft -t nat -X", "iptables-nft -t filter -F", "iptables-nft -P FORWARD ACCEPT", "iptables-nft-restore", "conntrack -F"} {
		if w.at(e) < 0 {
			t.Errorf("no %q", e)
		}
	}
	if w.stdin["iptables-nft-restore"] != bootIPT {
		t.Errorf("iptables got back %q", w.stdin["iptables-nft-restore"])
	}
	// The tables are flushed: loaded before that, the boot's own rules would be gone too.
	if load := w.at("iptables-nft-restore"); load < w.at("iptables-nft -t filter -F") || load < w.at("iptables-nft -P OUTPUT") || w.at("iptables-nft-save") > w.at("iptables-nft -t nat -F") {
		t.Errorf("save, flush, load: %q", w.events)
	}
}

// Removing a folder with a volume still mounted below it would delete the volume's files.
func TestAbortKeepsAFolderWithMounts(t *testing.T) {
	w := newWorld(t)
	must(t, w.restore())
	w.fail = "umount -R -l " + w.l.Path(w.p.Node.Shm[0].Target)
	err := w.abort()
	if !errors.Is(err, boom) || !exists(w.l.Path("/run/k3s/containerd")) {
		t.Fatalf("got %v", err)
	}
	// And it went on with the rest.
	if exists(w.l.Path("/sys/class/net/cni0")) || w.at("conntrack -F") < 0 {
		t.Error("stopped at the first error")
	}
}
