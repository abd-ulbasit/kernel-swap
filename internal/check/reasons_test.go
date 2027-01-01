package check

import (
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/abd-ulbasit/kernel-swap/internal/node"
)

const (
	allowList = `"devices":[{"allow":false,"access":"rwm"}`
	linux     = `"linux":{`
)

func TestPodReasons(t *testing.T) {
	ssCommand := func(w *world) string {
		p, _ := w.postgres()
		return "nsenter --net=" + p.NetNS + " ss -H -O -t -a -n -i -M"
	}
	mount := func(line string) func(*testing.T, *world) {
		return func(t *testing.T, w *world) {
			data, err := os.ReadFile(w.l.Path("/proc/9014/mountinfo"))
			if err != nil {
				t.Fatal(err)
			}
			w.write(t, "proc/9014/mountinfo", string(data)+line+"\n")
		}
	}
	config := func(old, new string) func(*testing.T, *world) {
		return func(t *testing.T, w *world) { w.config(t, old, new) }
	}
	addr := func(links string) func(*testing.T, *world) {
		return func(t *testing.T, w *world) {
			p, _ := w.postgres()
			w.f.Answer(addrCommand(p), []byte("["+links+"]"), nil)
		}
	}
	// unix: the first process has socket 501 open, the second 601.
	unix := func(ss string, first, second int) func(*testing.T, *world) {
		return func(t *testing.T, w *world) {
			p, _ := w.postgres()
			w.f.Answer("nsenter --net="+p.NetNS+" ss -H -O -x -a -n", []byte(ss), nil)
			w.open(t, first, "7", "socket:[501]")
			w.open(t, second, "7", "socket:[601]")
		}
	}
	// shared: the pod has a second container with process 13000. Two processes are attached.
	shared := func(first, second int) func(*testing.T, *world) {
		return func(t *testing.T, w *world) {
			_, c := w.postgres()
			w.process(t, 13000, 9014, "helper")
			w.write(t, "sys/fs/cgroup/"+c.Cgroup+"/cgroup.procs", "9014\n9176\n")
			w.write(t, "sys/fs/cgroup/"+c.ID+"/cgroup.procs", "13000\n")
			c.Name, c.Cgroup = "helper", c.ID
			w.n.Pods[1].Containers = append(w.n.Pods[1].Containers, c)
			for _, pid := range []int{first, second} {
				w.write(t, fmt.Sprintf("proc/%d/maps", pid), "7f10-7f11 rw-s 00000000 00:01 32768 /SYSV00001c84 (deleted)\n")
			}
		}
	}
	cases := []struct {
		name  string
		plant func(*testing.T, *world)
		words []string // nil: the pod still survives
	}{
		{"host network", func(t *testing.T, w *world) { w.n.Pods[1].HostNetwork, w.n.Pods[1].NetNS = true, "" }, []string{"host's network"}},
		{"multipath TCP", func(t *testing.T, w *world) {
			w.f.Answer(ssCommand(w), []byte("tcp LISTEN 0 1 *:80 *:*\nmptcp LISTEN 0 4096 *:8080 *:*\n"), nil)
		}, []string{"*:8080", "multipath TCP", "GODEBUG=multipathtcp=0", "Go"}},
		{"multipath connection, no listener", func(t *testing.T, w *world) {
			w.f.Answer(ssCommand(w), []byte("mptcp ESTAB 0 0 a:1 b:2\n"), nil)
		}, []string{"a:1", "multipath TCP"}},
		{"no window scale", func(t *testing.T, w *world) {
			w.f.Answer(ssCommand(w), []byte("tcp ESTAB 0 0 a:1 b:2 cubic rcv_wnd:5000\n"), nil)
		}, []string{"a:1", "b:2", "window scale"}},
		{"window scale", func(t *testing.T, w *world) {
			w.f.Answer(ssCommand(w), []byte("tcp ESTAB 0 0 a:1 b:2 cubic wscale:7,7\n"), nil)
		}, nil},
		{"TLS in the kernel", func(t *testing.T, w *world) {
			w.f.Answer(ssCommand(w), []byte("tcp ESTAB 0 0 a:1 b:2 cubic wscale:7,7 tcp-ulp-tls version: 1.3\n"), nil)
		}, []string{"a:1", "b:2", "tcp-ulp-tls"}},
		{"host device", config(linux, linux+`"devices":[{"path":"/dev/null","type":"c","major":1,"minor":3},{"path":"/dev/kvm","type":"c","major":10,"minor":232}],`),
			[]string{"/dev/kvm", "postgres"}},
		{"usual devices", config(allowList, allowList+`,{"allow":true,"type":"c","major":1,"minor":3,"access":"rwm"},{"allow":true,"type":"c","major":136,"access":"r"}`), nil},
		{"one letter", config(allowList, allowList+`,{"allow":true,"type":"c","major":10,"minor":232,"access":"m"}`), []string{"c 10:232"}},
		{"any device to make", config(allowList, allowList+`,{"allow":true,"type":"c","access":"m"}`), []string{"c *:*"}},
		{"major 137", config(allowList, allowList+`,{"allow":true,"type":"c","major":137,"minor":0,"access":"rwm"}`), []string{"c 137:0"}},
		{"major 252", config(allowList, allowList+`,{"allow":true,"type":"b","major":252,"access":"r"}`), []string{"b 252:*"}},
		{"usual name, other device", config(linux, linux+`"devices":[{"path":"/dev/null","type":"c","major":200,"minor":3}],`), []string{"/dev/null"}},
		{"rbd device", config(linux, linux+`"devices":[{"path":"/dev/rbd0","type":"b","major":252,"minor":0}],`), []string{"/dev/rbd0"}},
		{"rbd volume", mount("9 9 252:0 / /db rw - ext4 /dev/rbd0 rw"), []string{"/dev/rbd0", "/db"}},
		{"deleted source", mount("9 9 0:9 /x/f//deleted /etc/f rw - ext4 /dev/vda2 rw"), []string{"/etc/f", "deleted"}},
		{"deleted in the source field", mount("9 9 0:9 / /etc/g rw - ext4 /x//deleted rw"), []string{"/etc/g", "deleted"}},
		{"io_uring", func(t *testing.T, w *world) { w.open(t, 9176, "7", "anon_inode:[io_uring]") }, []string{"io_uring", "9176", "postgres", "Node.js", "seccompProfile"}},
		{"other open files", func(t *testing.T, w *world) { w.open(t, 9176, "7", "anon_inode:[eventpoll]") }, nil},
		{"AppArmor", func(t *testing.T, w *world) {
			w.config(t, `"process":{`, `"process":{"apparmorProfile":"cri-containerd.apparmor.d",`)
			w.write(t, "sys/module/apparmor/parameters/enabled", "Y\n")
		}, []string{"AppArmor", "cri-containerd.apparmor.d", "postgres"}},
		{"AppArmor off", config(`"process":{`, `"process":{"apparmorProfile":"x",`), nil},
		{"unconfined", func(t *testing.T, w *world) {
			w.config(t, `"process":{`, `"process":{"apparmorProfile":"unconfined",`)
			w.write(t, "sys/module/apparmor/parameters/enabled", "Y\n")
		}, nil},
		{"nft table of its own", func(t *testing.T, w *world) {
			p, _ := w.postgres()
			w.f.Answer("nsenter --net=/run/netns/"+filepath.Base(p.NetNS)+" nft ", []byte(`{"nftables":[{"table":{"family":"inet","name":"mine"}}]}`), nil)
		}, []string{"inet mine"}},
		{"NetworkPolicy inside the pod", func(t *testing.T, w *world) {
			p, _ := w.postgres()
			w.f.Answer("nsenter --net=/run/netns/"+filepath.Base(p.NetNS)+" iptables-legacy-save", []byte("*filter\n-A X -m set --match-set S src -j DROP\nCOMMIT\n"), nil)
		}, []string{"IP sets", "NetworkPolicy"}},
		{"kubectl debug --target", config(`{"type":"mount"}`, `{"type":"mount","path":"/proc/9014/ns/mnt"}`), []string{"mount namespace of another container", "postgres"}},
		{"shared process namespace", config(`{"type":"pid"}`, `{"type":"pid","path":"/proc/6307/ns/pid"}`), []string{"shareProcessNamespace", "postgres", "not tested"}},
		{"hostPID", config(`{"type":"pid"},`, ``), []string{"hostPID", "postgres"}},
		{"hostIPC", config(`{"type":"ipc",`, `{"type":"uts",`), []string{"hostIPC", "postgres"}},
		{"a folder of the machine in memory", mount("9 1 0:30 /promtail /run/promtail rw shared:2 - tmpfs tmpfs rw,mode=755"), []string{"/run/promtail", "in memory", "postgres"}},
		{"the same with the older kind", func(t *testing.T, w *world) {
			data, err := os.ReadFile(w.l.Path("/proc/self/mountinfo"))
			if err != nil {
				t.Fatal(err)
			}
			w.write(t, "proc/self/mountinfo", string(data)+"9 1 0:777 / /mnt/fast rw - ramfs ramfs rw\n")
			mount("9 1 0:777 /db /data rw - ramfs ramfs rw")(t, w)
		}, []string{"/mnt/fast", "in memory", "postgres"}},
		{"a volume of the pod in memory", func(t *testing.T, w *world) {
			target := "/var/lib/kubelet/pods/u/volumes/kubernetes.io~empty-dir/c"
			line := "9 1 0:999 / " + target + " rw - tmpfs tmpfs rw\n"
			data, err := os.ReadFile(w.l.Path("/proc/self/mountinfo"))
			if err != nil {
				t.Fatal(err)
			}
			w.write(t, "proc/self/mountinfo", string(data)+line)
			w.n.Tmpfs = append(w.n.Tmpfs, node.Mount{Target: target, Device: "0:999"})
			mount("9 1 0:999 / /cache rw - tmpfs tmpfs rw")(t, w)
		}, nil},
		{"another snapshotter", func(_ *testing.T, w *world) {
			_, c := w.postgres()
			w.n.Overlays = slices.DeleteFunc(slices.Clone(w.n.Overlays), func(m node.Mount) bool { return strings.Contains(m.Target, c.ID) })
		}, []string{"root file system", "postgres"}},
		{"the kubelet has another folder", func(t *testing.T, w *world) {
			p, _ := w.postgres()
			w.config(t, `"mounts":[`, `"mounts":[{"destination":"/x","source":"/data/kubelet/pods/`+p.UID+`/volumes/kubernetes.io~empty-dir/x"},`)
		}, []string{"/data/kubelet/pods/", "/var/lib/kubelet/pods/"}},
		{"two containers with System V memory", shared(9014, 13000), []string{"postgres and helper", "System V shared memory"}},
		{"one container with System V memory", shared(13000, 13000), nil},
		{"a unix socket to another container", unix("u_str ESTAB 0 0 /run/a b.sock 501 * 601\nu_str ESTAB 0 0 * 601 * 501\n", 9014, 6307), []string{"the sandbox", "container postgres", "unix socket"}},
		{"a unix socket to the machine", unix("u_dgr ESTAB 0 0 * 501 * 777\nu_dgr ESTAB 0 0 * 777 * 501\n", 9014, 6307), []string{"container postgres", "outside the pod", "unix socket"}},
		{"unix sockets inside one container", unix("u_str ESTAB 0 0 * 501 * 601\nu_str ESTAB 0 0 * 601 * 501\nu_str LISTEN 0 9 /s 700 * 0\n", 9014, 9176), nil},
		{"a unix socket nobody of the pod has open", unix("u_str ESTAB 0 0 * 801 * 802\n", 9014, 9176), nil},
		{"a namespace with a name", config(`"namespaces":[`, `"namespaces":[{"type":"network","path":"/var/run/netns/x"},`), nil},
		{"second interface", addr(`{"ifname":"lo","addr_info":[]},{"ifname":"eth0","addr_info":[]},{"ifname":"wg0","addr_info":[]}`), []string{"wg0"}},
		{"a tunnel the kernel made", addr(`{"ifname":"lo"},{"ifname":"tunl0"},{"ifname":"eth0"}`), []string{"tunl0"}},
		{"IPv6", addr(`{"ifname":"lo","addr_info":[{"local":"127.0.0.1"},{"local":"::1"}]},{"ifname":"eth0","addr_info":[{"local":"10.42.0.5"},{"local":"fe80::1"},{"local":"fd42::5"}]}`), []string{"eth0", "fd42::5"}},
		{"another address on loopback", addr(`{"ifname":"lo","addr_info":[{"local":"127.0.0.1"},{"local":"10.0.0.1"}]},{"ifname":"eth0"}`), []string{"lo", "10.0.0.1"}},
		{"link-local on loopback", addr(`{"ifname":"lo","addr_info":[{"local":"fe80::1"}]},{"ifname":"eth0"}`), []string{"lo", "fe80::1"}},
		{"terminal", config(`"process":{`, `"process":{"terminal":true,`), []string{"tty: true", "postgres"}},
		{"no pipe for its output", func(t *testing.T, w *world) { w.n.Pods[1].Containers[1].Stdout = "" }, []string{"container postgres", "log would end"}},
		{"no pipe for its errors", func(t *testing.T, w *world) { w.n.Pods[1].Containers[1].Stderr = "" }, []string{"container postgres", "log would end"}},
		{"kubectl exec", func(t *testing.T, w *world) { w.process(t, 12000, 1951, "sh\x00-i\x00") }, []string{"12000", "sh -i", "close", "postgres"}},
		{"a child of the container", func(t *testing.T, w *world) { w.process(t, 12000, 9014, "sh") }, nil},
		{"a child of the pod's sandbox", func(t *testing.T, w *world) { w.process(t, 12000, 6307, "sh") }, nil},
		{"allowed device", config(allowList, allowList+`,{"allow":true,"type":"c","major":10,"minor":232,"access":"rwm"}`), []string{"c 10:232", "postgres"}},
		{"every device", config(allowList, allowList+`,{"allow":true,"access":"rwm"}`), []string{"every device", "postgres"}},
		{"nfs", mount("9 9 0:9 / /data rw - nfs4 srv:/x rw"), []string{"/data", "nfs4", "postgres"}},
		{"fuse", mount("9 9 0:9 / /bucket rw - fuse.s3fs s3fs rw"), []string{"/bucket", "fuse.s3fs"}},
		{"cifs", mount("9 9 0:9 / /share rw - cifs //s/x rw"), []string{"/share", "cifs"}},
		{"ceph", mount("9 9 0:9 / /c rw - ceph x rw"), []string{"ceph"}},
		{"9p", mount("9 9 0:9 / /p rw - 9p x rw"), []string{"9p"}},
		{"fusectl is no remote volume", mount("9 9 0:9 / /sys/fs/fuse/connections rw - fusectl fusectl rw"), []string{"a fusectl", "would not be there again"}},
		{"user namespace", config(`"namespaces":[`, `"namespaces":[{"type":"user"},`), []string{"user namespace", "postgres", "not tested"}},
		{"NVIDIA", config(`"annotations":{`, `"annotations":{"nvidia.com/gpu":"0",`), []string{"nvidia.com/gpu", "postgres"}},
		{"CDI", config(`"annotations":{`, `"annotations":{"cdi.k8s.io/x":"y",`), []string{"cdi.k8s.io/x"}},
	}
	noWait(t, nil)
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			w := newWorld(t)
			c.plant(t, w)
			for i, v := range w.pods(t) {
				switch {
				case i != 1 && len(v.Reasons) != 0:
					t.Errorf("%s: %q", v.Pod, v.Reasons)
				case i == 1 && c.words == nil && len(v.Reasons) != 0:
					t.Errorf("reasons: %q", v.Reasons)
				case i == 1 && c.words != nil && len(v.Reasons) != 1:
					t.Errorf("want one reason: %q", v.Reasons)
				case i == 1:
					for _, word := range c.words {
						if !strings.Contains(v.Reasons[0], word) {
							t.Errorf("%q does not say %q", v.Reasons[0], word)
						}
					}
				}
			}
		})
	}
}

// nginx (9014) talks to php-fpm (9176) in one container, and closed its end between the list of connections and
// the look at the open files, as it does after each request. At the second look the pair is gone.
func TestAConnectionThatJustClosedIsNoReason(t *testing.T) {
	w := newWorld(t)
	p, _ := w.postgres()
	waits := noWait(t, func() { os.Remove(w.l.Path("/proc/9176/fd/7")) })
	w.f.Answer("nsenter --net="+p.NetNS+" ss -H -O -x -a -n", []byte("u_str ESTAB 0 0 * 501 * 601\nu_str ESTAB 0 0 /run/php.sock 601 * 501\n"), nil)
	w.open(t, 9176, "7", "socket:[601]")
	if got := w.pods(t)[1].Reasons; len(got) != 0 || *waits == 0 {
		t.Errorf("after %d waits: %q", *waits, got)
	}
}
