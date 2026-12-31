package check

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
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
		{"io_uring", func(t *testing.T, w *world) { w.open(t, 9176, "7", "anon_inode:[io_uring]") }, []string{"io_uring", "9176", "postgres"}},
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
		{"kubectl debug --target", config(`"namespaces":[`, `"namespaces":[{"type":"pid","path":"/proc/9014/ns/pid"},`), []string{"pid namespace of another container", "postgres"}},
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
		{"fusectl is no volume", mount("9 9 0:9 / /sys/fs/fuse/connections rw - fusectl fusectl rw"), nil},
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
