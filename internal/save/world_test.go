package save

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"syscall"
	"testing"

	"github.com/abd-ulbasit/kernel-swap/internal/node"
)

var boom = errors.New("boom")

// world is a small node in a test folder, and a Runner that behaves like its programs.
type world struct {
	l      node.Layout
	n      node.Node
	dir    string
	mu     sync.Mutex
	calls  []string
	paused map[string]bool
	failAt int
	fail   string // every command line that holds this fails
	cancel func() // called when fail matches, instead of failing
	output map[string]string
}

const (
	cni0  = `[{"ifindex":4,"ifname":"cni0","address":"aa:00:00:00:00:01","mtu":1450,"addr_info":[{"family":"inet","local":"10.42.0.1","prefixlen":24,"scope":"global"},{"family":"inet6","local":"fe80::1","prefixlen":64,"scope":"link"}]}]`
	links = `[{"ifindex":2,"ifname":"enp0s1","address":"52:00:00:00:00:01","mtu":1500},
 {"ifindex":11,"ifname":"veth11","address":"aa:00:00:00:00:11","mtu":1450,"master":"cni0","linkinfo":{"info_slave_data":{"hairpin":true}}},
 {"ifindex":12,"ifname":"veth12","address":"aa:00:00:00:00:12","mtu":1450,"master":"cni0","linkinfo":{"info_slave_data":{"hairpin":false}}}]`
	conntrack = `-A -t 8 -u ASSURED -s 10.42.0.5 -d 10.43.0.1 -g 192.168.1.2 -p tcp --sport 4000 --dport 443 --reply-port-src 6443 --reply-port-dst 4000 --state ESTABLISHED
-A -t 8 -u ASSURED -s 10.42.0.5 -d 1.1.1.1 -r 1.1.1.1 -n 192.168.1.2 -p tcp --sport 4001 --dport 443 --reply-port-src 443 --reply-port-dst 999 --state TIME_WAIT
-A -t 8 -u ASSURED -s 10.42.0.1 -d 10.42.0.5 -r 10.42.0.5 -q 10.42.0.1 -p tcp --sport 4002 --dport 80 --reply-port-src 80 --reply-port-dst 4002 --state ESTABLISHED
-A -t 8 -u ASSURED -s 10.42.0.1 -d 10.42.0.5 -r 10.42.0.5 -q 10.42.0.1 -p tcp --sport 4003 --dport 80 --reply-port-src 80 --reply-port-dst 4003 --state TIME_WAIT
-A -t 8 -u ASSURED -s 127.0.0.1 -d 127.0.0.1 -r 127.0.0.1 -q 127.0.0.1 -p tcp --sport 4004 --dport 6444 --reply-port-src 6444 --reply-port-dst 4004 --state ESTABLISHED
-A -t 8 -u ASSURED -s 192.168.1.9 -d 192.168.1.2 -r 192.168.1.2 -q 192.168.1.9 -p tcp --sport 4005 --dport 22 --reply-port-src 22 --reply-port-dst 4005 --state ESTABLISHED
-A -t 8 -s 10.42.0.5 -d 10.43.0.10 -g 10.42.0.6 -p udp --sport 4006 --dport 53 --reply-port-src 53 --reply-port-dst 4006
`
	iptables = "*nat\n:PREROUTING ACCEPT [0:0]\n-A PREROUTING -j KUBE\nCOMMIT\n*filter\n-A KUBE-FORWARD -m nfacct --nfacct-name x -j DROP\n-A KUBE-FORWARD -j ACCEPT\nCOMMIT\n"
)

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

func get(t *testing.T, path string) string {
	t.Helper()
	data, err := os.ReadFile(path)
	must(t, err)
	return string(data)
}

func state(rootfs, dest string) string {
	return `{"id":"x","config":{"labels":["bundle=/x"],"rlimit":9223372036854775807,"rootfs":"` + rootfs + `","mounts":[{"destination":"/proc"},{"destination":"` + dest + `","source":"<a&b>"}]}}`
}

func newWorld(t *testing.T) *world {
	t.Helper()
	root := t.TempDir()
	l := node.Layout{Root: root}
	w := &world{l: l, dir: filepath.Join(t.TempDir(), "img"), paused: map[string]bool{}, output: map[string]string{}}
	put(t, filepath.Join(w.dir, ".kernel-swap"), "")
	w.n.Pods = []node.Pod{
		w.pod(t, "a", "s1", "c1"),
		w.pod(t, "b", "s2", "c2"),
		{Namespace: "default", Name: "hostnet", HostNetwork: true},
	}
	// c1's image links /var/run to /run, c2's does not.
	rootfs := filepath.Join(w.n.Pods[0].Containers[1].Bundle, "rootfs")
	must(t, os.MkdirAll(filepath.Join(rootfs, "var"), 0o755))
	must(t, os.Symlink("/run", filepath.Join(rootfs, "var/run")))
	for _, id := range []string{"s1", "c1", "s2", "c2"} {
		put(t, w.statePath(id), state("/", "/var/run/secrets/token"))
	}
	put(t, l.Path("/sys/fs/cgroup/cpuset.cpus.effective"), "0-3\n")
	put(t, l.Path("/sys/fs/cgroup/kubepods.slice/cpu.weight"), "157\n")
	put(t, l.Path("/sys/fs/cgroup/kubepods.slice/p.slice/memory.max"), "max\n")
	put(t, l.Path("/sys/fs/cgroup/kubepods.slice/p.slice/cpu.stat"), "not saved\n")
	must(t, os.MkdirAll(l.Path("/run/flannel"), 0o755))
	put(t, l.Path("/run/netns/cni-a"), "")
	put(t, l.Path("/run/netns/cni-b"), "")
	w.mounts(t)
	return w
}

func (w *world) pod(t *testing.T, name, sandbox, container string) node.Pod {
	t.Helper()
	p := node.Pod{Namespace: "default", Name: name, NetNS: "/var/run/netns/cni-" + name}
	for i, id := range []string{sandbox, container} {
		c := node.Container{ID: id, Kind: []string{"sandbox", "container"}[i], Name: []string{"", "app"}[i],
			Bundle: filepath.Join(w.l.Tasks(), id), Pid: 100 + len(id), Cgroup: "kubepods.slice/p.slice/" + id + ".scope"}
		put(t, w.l.Path("/sys/fs/cgroup/"+c.Cgroup+"/memory.current"), "4096\n")
		put(t, w.l.Path("/sys/fs/cgroup/"+c.Cgroup+"/cgroup.procs"), "")
		must(t, os.MkdirAll(filepath.Join(c.Bundle, "rootfs"), 0o755))
		if i == 1 {
			c.Stdout, c.Stderr = pipe(t, id+" out\n"), pipe(t, id+" err\n")
		}
		p.Containers = append(p.Containers, c)
	}
	return p
}

// pipe is a named pipe with text in it, held open as the shim does.
func pipe(t *testing.T, text string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "pipe")
	must(t, syscall.Mkfifo(path, 0o600))
	f, err := os.OpenFile(path, os.O_RDWR|syscall.O_NONBLOCK, 0)
	must(t, err)
	t.Cleanup(func() { f.Close() })
	_, err = f.WriteString(text)
	must(t, err)
	return path
}

// mounts: the root disk, one tmpfs volume, a bind from the disk and a bind of a part of the tmpfs.
func (w *world) mounts(t *testing.T) {
	const pods = "/var/lib/kubelet/pods"
	put(t, w.l.Path("/proc/self/mountinfo"), `1 0 8:1 / / rw - ext4 /dev/vda1 rw
2 1 0:50 / `+pods+`/u/volumes/token rw - tmpfs tmpfs rw
3 1 8:1 /var/lib/data\040x `+pods+`/u/volumes/data rw - ext4 /dev/vda1 rw
4 1 0:50 /sub `+pods+`/u/volume-subpaths/s ro - tmpfs tmpfs rw
5 1 0:5 net:[4026532383] /run/netns/cni-a rw shared:869 - nsfs nsfs rw
6 1 0:5 net:[4026532446] /run/netns/cni-b rw shared:870 - nsfs nsfs rw
`)
	w.n.Tmpfs = []node.Mount{{Source: "tmpfs", Target: pods + "/u/volumes/token", Type: "tmpfs", Root: "/"}}
	w.n.Shm = []node.Mount{{Source: "shm", Target: "/run/k3s/s1/shm", Type: "tmpfs", Root: "/"}}
	w.n.Binds = []node.Mount{
		{Source: "/dev/vda1", Target: pods + "/u/volumes/data", Type: "ext4", Root: "/var/lib/data x"},
		{Source: "tmpfs", Target: pods + "/u/volume-subpaths/s", Type: "tmpfs", Root: "/sub", Options: "ro,relatime"},
	}
	must(t, os.MkdirAll(w.l.Path(pods+"/u/volumes/data"), 0o755))
	put(t, w.l.Path(pods+"/u/volume-subpaths/s"), "a single file")
}

func (w *world) statePath(id string) string {
	return w.l.Path("/run/containerd/runc/k8s.io/" + id + "/state.json")
}

func (w *world) Run(ctx context.Context, stdin []byte, name string, args ...string) ([]byte, error) {
	w.mu.Lock()
	defer w.mu.Unlock()
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	line := strings.Join(append([]string{filepath.Base(name)}, args...), " ")
	w.calls = append(w.calls, line)
	matched := w.fail != "" && strings.Contains(line, w.fail)
	if matched && w.cancel != nil {
		w.cancel()
		return nil, context.Canceled
	}
	if matched || len(w.calls) == w.failAt {
		if i := slices.Index(args, "--work-path"); i >= 0 {
			os.MkdirAll(args[i+1], 0o700)
			os.WriteFile(filepath.Join(args[i+1], "dump.log"), []byte("(00.1) Warn\n(00.2) Error (criu/x.c:1): no luck\n(00.3) Error: more\n"), 0o600)
		}
		return nil, fmt.Errorf("run %s: %w", line, boom)
	}
	return w.answer(line, args)
}

func (w *world) answer(line string, args []string) ([]byte, error) {
	last := ""
	if len(args) > 0 {
		last = args[len(args)-1]
	}
	flag := func(name string) string { return args[slices.Index(args, name)+1] }
	for part, out := range w.output {
		if strings.Contains(line, part) {
			return []byte(out), nil
		}
	}
	switch {
	case strings.Contains(line, " find /proc/sys/net "):
		return []byte("/proc/sys/net/core/somaxconn:" + map[string]string{"--net=/var/run/netns/cni-a": "4096", "--net=/var/run/netns/cni-b": "512"}[args[0]] + "\n"), nil
	case strings.HasPrefix(line, "runc ") && slices.Contains(args, "pause"):
		w.paused[last] = true
	case strings.HasPrefix(line, "runc ") && slices.Contains(args, "resume"):
		if !w.paused[last] {
			return nil, errors.New("container not paused")
		}
		delete(w.paused, last)
	case strings.HasPrefix(line, "runc ") && slices.Contains(args, "list"):
		var list []map[string]string
		for _, id := range slices.Sorted(maps.Keys(w.paused)) {
			list = append(list, map[string]string{"id": id, "status": "paused"})
		}
		list = append(list, map[string]string{"id": "other", "status": "running"})
		return json.Marshal(list)
	case strings.HasPrefix(line, "runc ") && slices.Contains(args, "checkpoint"):
		os.MkdirAll(flag("--image-path"), 0o700)
		return nil, os.WriteFile(filepath.Join(flag("--image-path"), "pages-1.img"), []byte(last), 0o600)
	case strings.HasPrefix(line, "tar "):
		return nil, os.WriteFile(flag("-cpf"), []byte("tar"), 0o600)
	case strings.HasPrefix(line, "conntrack "):
		return []byte(conntrack), nil
	case strings.HasSuffix(line, "iptables-nft-save"):
		if strings.Contains(line, "cni-a") {
			return []byte("*nat\n-A PREROUTING -j SVCLB-A\nCOMMIT\n"), nil
		}
		if strings.HasPrefix(line, "iptables") {
			return []byte(iptables), nil
		}
	case line == "ip -j -d link show":
		return []byte(links), nil
	case line == "ip -j addr show dev cni0":
		return []byte(cni0), nil
	case line == "ip -j route show default":
		return []byte(`[{"dst":"default","gateway":"192.168.1.1","dev":"enp0s1"}]`), nil
	case line == "ip -j addr show dev enp0s1":
		return []byte(`[{"ifname":"enp0s1","addr_info":[{"family":"inet","local":"192.168.1.2","prefixlen":24,"scope":"global"}]}]`), nil
	case strings.Contains(line, "-j addr show dev eth0"):
		peer, ip := 11, "10.42.0.5"
		if args[1] == "cni-b" {
			peer, ip = 12, "10.42.0.6"
		}
		return fmt.Appendf(nil, `[{"ifname":"eth0","link_index":%d,"address":"bb:00:00:00:00:%d","mtu":1450,"addr_info":[{"family":"inet","local":%q,"prefixlen":24,"scope":"global"}]}]`, peer, peer, ip), nil
	case strings.HasSuffix(line, "route show"):
		return []byte("default via 10.42.0.1 dev eth0 \n10.42.0.0/24 dev eth0 proto kernel scope link src 10.42.0.5 linkdown \n"), nil
	case strings.Contains(line, "nft list tables"):
		return []byte("table inet CRIU-123\ntable ip nat\ntable ip CRIU\n"), nil
	}
	return nil, nil
}

// matching returns the positions of the calls that hold part.
func (w *world) matching(part string) []int {
	var at []int
	for i, c := range w.calls {
		if strings.Contains(c, part) {
			at = append(at, i)
		}
	}
	return at
}
