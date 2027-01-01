package restore

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/abd-ulbasit/kernel-swap/internal/firewall"
	"github.com/abd-ulbasit/kernel-swap/internal/node"
	"github.com/abd-ulbasit/kernel-swap/internal/plan"
	"github.com/abd-ulbasit/kernel-swap/internal/save"
	"github.com/abd-ulbasit/kernel-swap/internal/shim"
)

var boom = errors.New("boom")

const (
	rootMount = "1 0 8:1 / / rw - ext4 /dev/vda1 rw\n"
	kubelet   = "/var/lib/kubelet/pods/u/"
	savedIPT  = "*nat\n-A PREROUTING -j KUBE\nCOMMIT\n*filter\n:FORWARD DROP [0:0]\nCOMMIT\n"
	bootIPT   = "*filter\n:INPUT ACCEPT [0:0]\n-A INPUT -j HOSTFIREWALL\nCOMMIT\n"
	podIPT    = "*nat\n-A PREROUTING -j SVCLB\nCOMMIT\n"
)

// world is a new kernel right after the jump: a test folder, a Runner that changes it the way
// the real programs would, and a shim starter.
type world struct {
	before   func(event string)
	l        node.Layout
	p        *plan.Plan
	dir      string
	mu       sync.Mutex
	events   []string // commands and starts, in order
	stdin    map[string]string
	failAt   int
	since    string // rules that another program wrote
	unpacked string // more names that tar prints for a file system in memory
	fail     string
	pids     map[string]int
	deaf     bool     // CRIU does not run the script that keeps a container asleep
	early    []string // containers that ran while another was still missing
}

func must(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}

func put(t *testing.T, path, text string) {
	t.Helper()
	must(t, os.MkdirAll(filepath.Dir(path), 0o755))
	must(t, os.WriteFile(path, []byte(text), 0o600))
}

func get(path string) string {
	data, err := os.ReadFile(path)
	if err != nil {
		return err.Error()
	}
	return string(data)
}

func exists(path string) bool {
	_, err := os.Lstat(path)
	return err == nil
}

func newWorld(t *testing.T) *world {
	t.Helper()
	l := node.Layout{Root: t.TempDir()}
	w := &world{l: l, dir: t.TempDir(), stdin: map[string]string{},
		pids: map[string]int{"s1": 200, "s2": 300, "c1": 400, "c2": 500}}
	w.p = &plan.Plan{}
	w.p.Node.Pods = []node.Pod{w.pod("a", "s1", "c1", 100), w.pod("b", "s2", "c2", 200),
		{Name: "hostnet", HostNetwork: true}}
	tasks := "/run/k3s/containerd/io.containerd.runtime.v2.task/k8s.io/"
	w.p.Node.Overlays = []node.Mount{
		{Source: "overlay", Target: tasks + "s1/rootfs", Type: "overlay", Options: "rw,relatime,seclabel,lowerdir=1/fs:2/fs,inode64"},
		{Source: "overlay", Target: tasks + "c1/rootfs", Type: "overlay", Options: "rw,lowerdir=3/fs"},
	}
	w.p.Node.Shm = []node.Mount{{Source: "shm", Target: "/run/k3s/containerd/shm-s1", Type: "tmpfs", Options: "rw,nosuid,size=65536k"}}
	w.p.Node.Tmpfs = []node.Mount{{Source: "tmpfs", Target: kubelet + "token", Type: "tmpfs", Options: "rw,seclabel"}}
	w.p.Node.Binds = []node.Mount{{Target: kubelet + "data"}, {Target: kubelet + "subpath"}}
	put(t, l.Path("/proc/self/mountinfo"), rootMount)
	put(t, l.Path("/sys/fs/cgroup/kubepods.slice/cgroup.kill"), "")
	put(t, l.Path("/sys/fs/cgroup/kubepods.slice/cgroup.events"), "populated 0\nfrozen 0\n")
	put(t, l.Path("/proc/sys/vm/max_map_count"), "65530\n")
	put(t, l.Path("/proc/sys/vm/swappiness"), "60\n")
	put(t, l.Path("/sys/fs/cgroup/kubepods.slice/cpu.weight"), "100\n")
	put(t, l.Path("/sys/fs/cgroup/kubepods.slice/p.slice/memory.max"), "max\n")
	w.images(t)
	return w
}

func (w *world) pod(name, sandbox, container string, pid int) node.Pod {
	p := node.Pod{Namespace: "default", Name: name, NetNS: "/var/run/netns/cni-" + name}
	for i, id := range []string{sandbox, container} {
		c := node.Container{ID: id, Kind: []string{"sandbox", "container"}[i], Bundle: filepath.Join(w.l.Tasks(), id),
			Cgroup: "kubepods.slice/p.slice/" + id + ".scope",
			Stdout: w.l.Path("/io/" + id + "-out"), Stderr: w.l.Path("/io/" + id + "-err"), Pid: pid + i}
		p.Containers = append(p.Containers, c)
	}
	return p
}

// images writes what save.Save leaves in the folder.
func (w *world) images(t *testing.T) {
	t.Helper()
	write := func(name string, v any) {
		data, err := json.Marshal(v)
		must(t, err)
		put(t, filepath.Join(w.dir, name), string(data))
	}
	net := save.Net{Bridge: save.Link{Name: "cni0", MAC: "aa:00:00:00:00:01", MTU: 1450, Addrs: []string{"10.42.0.1/24"}}}
	for i, name := range []string{"cni-a", "cni-b"} {
		n := fmt.Sprint(11 + i)
		net.Pods = append(net.Pods, save.PodNet{NetNS: name, Hairpin: i == 0,
			Settings: map[string]string{"net.core.somaxconn": []string{"1024", "512"}[i], "net.ipv4.ip_forward": "1", "net.ipv4.old": "5"},
			Eth:      save.Link{Name: "eth0", MAC: "bb:00:00:00:00:" + n, MTU: 1400, Addrs: []string{"10.42.0." + n + "/24"}},
			Host:     save.Link{Name: "veth" + n, MAC: "cc:00:00:00:00:" + n, MTU: 1400},
			Routes:   []string{"default via 10.42.0.1 dev eth0", "10.42.0.0/24 dev eth0 proto kernel scope link"}})
	}
	net.Host = firewall.Rules{"iptables-nft": savedIPT}
	net.Pods[0].Firewall = firewall.Rules{"iptables-nft": podIPT, "iptables-legacy": podIPT}
	write(save.NetFile, net)
	write(save.BindFile, []save.Bind{
		{Source: "/var/lib/data", Target: kubelet + "data", Dir: true},
		{Source: kubelet + "token/one", Target: kubelet + "subpath", ReadOnly: true},
	})
	write(save.CgroupFile, map[string]string{"kubepods.slice/cpu.weight": "157", "kubepods.slice/p.slice/memory.max": "max"})
	put(t, filepath.Join(w.dir, save.PinFile), "{}")
	put(t, filepath.Join(w.dir, save.ConntrackFile), "-A -p tcp\n")
	put(t, filepath.Join(w.dir, save.PodConntrackFile("cni-a")), "-A -p tcp\n")
	write(save.SettingsFile, map[string]string{"vm.max_map_count": "262144", "vm.swappiness": "60", "vm.not_here": "1"})
}

// bundles is what unpacking run.tar brings back.
func (w *world) bundles() {
	for _, p := range w.p.Node.Pods {
		for _, c := range p.Containers {
			spec := `{"big":9223372036854775807,"mounts":[{"destination":"/var/run/secrets"}],"linux":{"namespaces":[{"type":"mount"},{"type":"network","path":"/var/run/netns/x"}]}}`
			if c.Kind == "container" {
				old := fmt.Sprint(p.Containers[0].Pid)
				spec = `{"mounts":[{"destination":"/var/run/secrets"}],"linux":{"namespaces":[{"type":"pid"},{"type":"ipc","path":"/proc/` + old +
					`/ns/ipc"},{"type":"network","path":"/proc/` + old + `/ns/net"}]}}`
			}
			os.MkdirAll(filepath.Join(c.Bundle, "rootfs/var"), 0o755)
			os.Symlink("/run", filepath.Join(c.Bundle, "rootfs/var/run"))
			os.WriteFile(filepath.Join(c.Bundle, "config.json"), []byte(spec), 0o600)
		}
	}
	for _, name := range []string{"containerd.sock", "containerd.sock.ttrpc"} {
		os.WriteFile(w.l.Path("/run/k3s/containerd/"+name), nil, 0o600)
	}
}

func (w *world) step(event string) error {
	if w.before != nil {
		w.before(event)
	}
	w.events = append(w.events, event)
	if len(w.events) == w.failAt || w.fail != "" && strings.Contains(event, w.fail) {
		return fmt.Errorf("%s: %w", event, boom)
	}
	return nil
}

func (w *world) Run(_ context.Context, stdin []byte, name string, args ...string) ([]byte, error) {
	w.mu.Lock()
	defer w.mu.Unlock()
	line := strings.Join(append([]string{name}, args...), " ")
	if stdin != nil {
		w.stdin[line] = string(stdin)
	}
	if err := w.step(line); err != nil {
		return nil, err
	}
	last := args[max(len(args)-1, 0):]
	info := w.l.Path("/proc/self/mountinfo")
	switch {
	case name == "tar" && strings.Contains(line, save.RunTar):
		w.bundles()
	case strings.Contains(line, " find /proc/sys/net "):
		somaxconn := "4096" // until somebody sets it in this network
		for _, e := range w.events {
			if value, ok := strings.CutPrefix(e, "nsenter "+args[0]+" sysctl -qw net.core.somaxconn="); ok {
				somaxconn = value
			}
			if strings.HasPrefix(e, "start s1 ") && strings.HasSuffix(args[0], "cni-a") {
				somaxconn = "77" // runc writes what the pod asks for
			}
		}
		return []byte("/proc/sys/net/core/somaxconn:" + somaxconn + "\n/proc/sys/net/ipv4/ip_forward:1\n"), nil
	case strings.Contains(line, " -xpvf "): // prints what it unpacks: here only the folder itself
		return []byte("./\n" + w.unpacked), nil
	case name == "mount" || name == "env":
		if !slices.Contains(args, "-o") || !strings.Contains(line, "remount") {
			f, _ := os.OpenFile(info, os.O_APPEND|os.O_WRONLY, 0)
			fmt.Fprintf(f, "9 1 0:9 / %s rw - tmpfs tmpfs rw\n", last[0])
			f.Close()
		}
	case name == "umount":
		lines := strings.SplitAfter(get(info), "\n")
		lines = slices.DeleteFunc(lines, func(l string) bool { return strings.Contains(l, " "+last[0]+" ") })
		os.WriteFile(info, []byte(strings.Join(lines, "")), 0o600)
	case name == "ip" && strings.HasPrefix(line, "ip netns add"):
		os.MkdirAll(w.l.Path("/run/netns"), 0o755)
		os.WriteFile(w.l.Path("/run/netns/"+last[0]), nil, 0o600)
	case name == "ip" && strings.HasPrefix(line, "ip netns delete"):
		os.Remove(w.l.Path("/run/netns/" + last[0]))
	case line == "ip link add cni0 type bridge":
		os.MkdirAll(w.l.Path("/sys/class/net/cni0"), 0o755)
	case line == "ip link delete cni0":
		os.Remove(w.l.Path("/sys/class/net/cni0"))
	case line == "iptables-nft-save":
		return []byte(bootIPT + w.since), nil
	}
	return nil, nil
}

func (w *world) Start(_ context.Context, c shim.Container) (int, error) {
	id := c.ID
	w.mu.Lock()
	defer w.mu.Unlock()
	if err := w.step(fmt.Sprintf("start %s image=%s", id, strings.TrimPrefix(c.Image, w.dir))); err != nil {
		return 0, err
	}
	if !strings.HasSuffix(c.Bundle, id) || !strings.HasSuffix(c.Stdout, id+"-out") || !strings.HasSuffix(c.Stderr, id+"-err") ||
		c.KeptStdout != filepath.Join(w.dir, "output", id+".stdout") || c.KeptStderr != filepath.Join(w.dir, "output", id+".stderr") {
		return 0, errors.New("wrong arguments")
	}
	if c.Image != "" {
		w.comesBack(id)
	}
	return w.pids[id], nil
}

func (w *world) group(id, file string) string {
	return w.l.Path("/sys/fs/cgroup/kubepods.slice/p.slice/" + id + ".scope/" + file)
}

// comesBack: CRIU has the container complete, runs its script, and lets go of it. Those that are back
// already have to be asleep still.
func (w *world) comesBack(id string) {
	for _, p := range w.p.Node.Pods {
		for _, c := range p.Programs() {
			if exists(w.group(c.ID, "cgroup.freeze")) && get(w.group(c.ID, "cgroup.freeze")) != "1" {
				w.early = append(w.early, c.ID)
			}
		}
	}
	state := "0"
	if exists(w.l.Path(Asleep)) && !w.deaf {
		state = "1"
	}
	os.MkdirAll(w.l.Path("/sys/fs/cgroup/kubepods.slice/p.slice/"+id+".scope"), 0o755)
	os.WriteFile(w.group(id, "cgroup.freeze"), []byte(state), 0o600)
	os.WriteFile(w.group(id, "cgroup.events"), []byte("populated 1\nfrozen "+state+"\n"), 0o600)
}

func (w *world) restore() error {
	return Restore(context.Background(), w, w.l, w.p, w.dir, w, func(string) {})
}

func (w *world) abort() error {
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	return Abort(ctx, w, w.l, w.p, w.dir)
}

func (w *world) at(part string) int {
	for i, e := range w.events {
		if strings.Contains(e, part) {
			return i
		}
	}
	return -1
}
