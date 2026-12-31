package check

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/abd-ulbasit/kernel-swap/internal/node"
	"github.com/abd-ulbasit/kernel-swap/internal/run"
)

const (
	testdata = "../node/testdata"
	noTables = `{"nftables":[{"metainfo":{}}]}`
	pgSSLine = " ss -H -O -t -a -n -i -M"
)

// open links a file descriptor of the process to what it has open.
func (w *world) open(t *testing.T, pid int, fd, target string) {
	t.Helper()
	if err := os.Symlink(target, w.l.Path(fmt.Sprintf("/proc/%d/fd/%s", pid, fd))); err != nil {
		t.Fatal(err)
	}
}

// process adds a process to the postgres container, as the kernel would show it.
func (w *world) process(t *testing.T, pid, parent int, command string) {
	t.Helper()
	_, c := w.postgres()
	w.write(t, fmt.Sprintf("proc/%d/status", pid), fmt.Sprintf("PPid:\t%d\nNSpid:\t%d\t99\nRssAnon:\t4 kB\nRssShmem:\t2 kB\nVmSwap:\t1 kB\n", parent, pid))
	w.write(t, fmt.Sprintf("proc/%d/cmdline", pid), command)
	if err := os.MkdirAll(w.l.Path(fmt.Sprintf("/proc/%d/fd", pid)), 0o755); err != nil {
		t.Fatal(err)
	}
	procs := "/sys/fs/cgroup/" + c.Cgroup + "/cgroup.procs"
	data, err := os.ReadFile(w.l.Path(procs))
	if err != nil {
		t.Fatal(err)
	}
	w.write(t, procs, string(data)+fmt.Sprintf("%d\n", pid))
}

// noWait makes the retries take no time. after is called in each pause.
func noWait(t *testing.T, after func()) *int {
	t.Helper()
	real, count := pause, new(int)
	t.Cleanup(func() { pause = real })
	pause = func(context.Context, time.Duration) error {
		*count++
		if after != nil {
			after()
		}
		return nil
	}
	return count
}

type world struct {
	l node.Layout
	n node.Node
	f *run.Fake
}

func newWorld(t *testing.T) *world {
	t.Helper()
	w := &world{l: node.Layout{Root: t.TempDir()}, f: &run.Fake{}}
	if err := os.CopyFS(w.l.Root, os.DirFS(testdata+"/tree")); err != nil {
		t.Fatal(err)
	}
	n, err := node.Read(w.l)
	if err != nil {
		t.Fatal(err)
	}
	w.n = n
	// The tree holds no open files. Every process gets an empty list of them.
	status, err := filepath.Glob(filepath.Join(w.l.Root, "proc/*/status"))
	if err != nil {
		t.Fatal(err)
	}
	for _, file := range status {
		if err := os.MkdirAll(filepath.Join(filepath.Dir(file), "fd"), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	w.f.Answer("nft ", []byte(noTables), nil)
	for _, p := range n.Pods {
		for i, c := range p.Containers {
			if c.Kind == "container" { // git keeps no named pipes, so node.Read found none
				p.Containers[i].Stdout, p.Containers[i].Stderr = "out", "err"
			}
		}
		w.f.Answer("nsenter --net=/run/netns/"+filepath.Base(p.NetNS)+" nft ", []byte(noTables), nil)
		data, err := os.ReadFile(testdata + "/cmd/ss-mptcp." + filepath.Base(p.NetNS) + ".txt")
		if err != nil {
			t.Fatal(err)
		}
		w.f.Answer("nsenter --net="+p.NetNS+" ss -H -O -t -a -n -i -M", data, nil)
		data, err = os.ReadFile(testdata + "/cmd/addr." + filepath.Base(p.NetNS) + ".json")
		if err != nil {
			t.Fatal(err)
		}
		w.f.Answer(addrCommand(p), data, nil)
	}
	return w
}

func addrCommand(p node.Pod) string { return "ip -n " + filepath.Base(p.NetNS) + " -j addr show" }

func (w *world) write(t *testing.T, path, text string) {
	t.Helper()
	full := filepath.Join(w.l.Root, path)
	if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(full, []byte(text), 0o644); err != nil {
		t.Fatal(err)
	}
}

// postgres is the second pod, and its container the second of the pod.
func (w *world) postgres() (node.Pod, node.Container) { return w.n.Pods[1], w.n.Pods[1].Containers[1] }

// config changes the postgres container's config.json.
func (w *world) config(t *testing.T, old, new string) {
	t.Helper()
	_, c := w.postgres()
	path := filepath.Join(c.Bundle, "config.json")
	data, err := os.ReadFile(path)
	if err != nil || !strings.Contains(string(data), old) {
		t.Fatalf("%q not in %s: %v", old, path, err)
	}
	if err := os.WriteFile(path, []byte(strings.Replace(string(data), old, new, 1)), 0o644); err != nil {
		t.Fatal(err)
	}
}

func (w *world) pods(t *testing.T) []Verdict {
	t.Helper()
	v, err := Pods(context.Background(), w.f, w.l, w.n)
	if err != nil {
		t.Fatal(err)
	}
	return v
}

func TestRealNodeWillSurvive(t *testing.T) {
	w := newWorld(t)
	v := w.pods(t)
	if len(v) != 8 || v[1].Pod != "default/postgres-0" {
		t.Fatalf("verdicts: %+v", v)
	}
	for _, one := range v {
		if len(one.Reasons) != 0 {
			t.Errorf("%s: %q", one.Pod, one.Reasons)
		}
	}
}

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

// A health check by exec comes and goes. Only a process that stays is a shell somebody left open.
func TestShortExecPasses(t *testing.T) {
	for name, ends := range map[string]func(t *testing.T, w *world){
		"it ends": func(t *testing.T, w *world) { os.RemoveAll(w.l.Path("/proc/12000")) },
		"the next one": func(t *testing.T, w *world) {
			os.RemoveAll(w.l.Path("/proc/12000"))
			if _, err := os.Stat(w.l.Path("/proc/12001")); err != nil {
				w.process(t, 12001, 1951, "probe")
			}
		},
	} {
		w := newWorld(t)
		w.process(t, 12000, 1951, "probe")
		waits := noWait(t, func() { ends(t, w) })
		if got := w.pods(t)[1].Reasons; len(got) != 0 {
			t.Errorf("%s: %q", name, got)
		}
		if *waits == 0 {
			t.Errorf("%s: it did not look again", name)
		}
	}
}

func TestExecIsGivenThreeSeconds(t *testing.T) {
	w := newWorld(t)
	w.process(t, 12000, 1951, "sh")
	var waited time.Duration
	real := pause
	defer func() { pause = real }()
	pause = func(_ context.Context, d time.Duration) error { waited += d; return nil }
	if got := w.pods(t)[1].Reasons; len(got) != 1 || waited != 3*time.Second {
		t.Errorf("%q after %v", got, waited)
	}
}

func TestPodsFailsWhenItCannotLook(t *testing.T) {
	for name, harm := range map[string]func(*testing.T, *world){
		"ss": func(_ *testing.T, w *world) { w.f.FailNth(2, errors.New("no ss")) },
		"ss output": func(_ *testing.T, w *world) {
			w.f.Answer("nsenter", []byte("what is this\n"), nil)
			w.n.Pods[1].NetNS = "x"
		},
		"addresses":      func(_ *testing.T, w *world) { w.f.Answer(addrCommand(w.n.Pods[1]), nil, errors.New("no ip")) },
		"address output": func(_ *testing.T, w *world) { w.f.Answer(addrCommand(w.n.Pods[1]), []byte("{"), nil) },
		"not an address": func(_ *testing.T, w *world) {
			w.f.Answer(addrCommand(w.n.Pods[1]), []byte(`[{"ifname":"lo"},{"ifname":"eth0","addr_info":[{"local":"x"}]}]`), nil)
		},
		"no eth0":     func(_ *testing.T, w *world) { w.f.Answer(addrCommand(w.n.Pods[1]), []byte(`[{"ifname":"lo"}]`), nil) },
		"no loopback": func(_ *testing.T, w *world) { w.f.Answer(addrCommand(w.n.Pods[1]), []byte(`[{"ifname":"eth0"}]`), nil) },
		"config":      func(t *testing.T, w *world) { w.config(t, "{", "[") },
		"mounts":      func(_ *testing.T, w *world) { os.Remove(w.l.Path("/proc/9014/mountinfo")) },
	} {
		w := newWorld(t)
		noWait(t, nil)
		harm(t, w)
		if _, err := Pods(context.Background(), w.f, w.l, w.n); err == nil || !strings.Contains(err.Error(), "default/") {
			t.Errorf("%s: %v", name, err)
		}
	}
}

func FuzzSpec(f *testing.F) {
	f.Add([]byte(`{"linux":{"devices":[{"path":"/dev/x"}],"resources":{"devices":[{"allow":true}]},"namespaces":[{"type":"user"}]},"annotations":{"a":"b"}}`))
	f.Fuzz(func(t *testing.T, data []byte) { specReasons("c", data, true, 1) })
}

func FuzzInterfaces(f *testing.F) {
	f.Add([]byte(`[{"ifname":"lo","addr_info":[{"local":"::1"}]},{"ifname":"eth0"}]`))
	f.Fuzz(func(t *testing.T, data []byte) {
		r := &run.Fake{}
		r.Answer("ip", data, nil)
		interfaceReasons(t.Context(), r, "x")
	})
}

func FuzzMultipath(f *testing.F) {
	f.Add([]byte("mptcp LISTEN 0 4096 *:8080 *:*\n"))
	f.Fuzz(func(t *testing.T, data []byte) { socketReasons(data) })
}

func FuzzVersion(f *testing.F) {
	f.Add("Version: 4.3\nGitID: v4.3\n")
	f.Fuzz(func(t *testing.T, s string) { criuVersion(s) })
}
