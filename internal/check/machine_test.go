package check

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/abd-ulbasit/kernel-swap/internal/node"
	"github.com/abd-ulbasit/kernel-swap/internal/run"
)

const kernel = "6.99.0"

// ready is a world in which a swap can start.
func ready(t *testing.T) *world {
	t.Helper()
	w := newWorld(t)
	w.write(t, "boot/vmlinuz-"+kernel, "k")
	w.write(t, "boot/initramfs-"+kernel+".img", "i")
	config := "# comment\n"
	for i, option := range kernelOptions {
		config += option + "=" + []string{"y", "m"}[i%2] + "\n"
	}
	w.write(t, "boot/config-"+kernel, config)
	w.write(t, "sys/fs/cgroup/cgroup.controllers", "cpu memory\n")
	w.write(t, "sys/fs/selinux/enforce", "0")
	// Every process: 100 kB of its own, 3 kB swapped out. It also sees the shared memory of its container, which must not count again.
	status, err := filepath.Glob(filepath.Join(w.l.Root, "proc/*/status"))
	if err != nil {
		t.Fatal(err)
	}
	for _, file := range status {
		data, err := os.ReadFile(file)
		if err != nil {
			t.Fatal(err)
		}
		text := rssLines.ReplaceAllString(string(data), "") + "RssAnon:\t100 kB\nRssShmem:\t900000 kB\nVmSwap:\t3 kB\n"
		if err := os.Chmod(file, 0o600); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(file, []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	for _, p := range w.n.Pods {
		for _, c := range p.Containers {
			w.write(t, filepath.Join("sys/fs/cgroup", c.Cgroup, "memory.stat"), "anon 5\nshmem 20480\nshmem_thp 7\n")
		}
	}
	for _, m := range slices.Concat(w.n.Tmpfs, w.n.Binds) {
		if err := os.MkdirAll(w.l.Path(m.Target), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	w.write(t, strings.TrimPrefix(w.n.Shm[0].Target, "/")+"/file", strings.Repeat("x", 1000))
	for _, m := range w.n.Shm[1:] {
		if err := os.MkdirAll(w.l.Path(m.Target), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	w.f.Answer("criu --version", []byte("Version: 4.3\nGitID: v4.3\n"), nil)
	w.write(t, "proc/cmdline", "BOOT_IMAGE=/vmlinuz root=/dev/vda1 ro\n")
	for _, name := range []string{"runc", "containerd-shim-runc-v2"} {
		w.write(t, "var/lib/rancher/k3s/data/current/bin/"+name, "")
	}
	w.f.Answer(linkCommand, []byte(`[{"ifname":"eth0","qdisc":"fq_codel"},{"ifname":"eth1","master":"bond0","qdisc":"mq"},{"ifname":"veth1","master":"cni0","qdisc":"noqueue"}]`), nil)
	return w
}

const linkCommand = "ip -j -d link show"

// need is 24 processes of 103 kB, 20 kB of shared memory in each of 17 containers, a file of 1000 bytes in one /dev/shm, and 512 MiB.
const need = 24*103<<10 + 17*20480 + 1000 + 512<<20

var rssLines = regexp.MustCompile(`(?m)^(RssAnon|RssShmem|VmSwap):.*\n`)

func freeIs(t *testing.T, n uint64) {
	old := freeBytes
	freeBytes = func(string) (uint64, error) { return n, nil }
	t.Cleanup(func() { freeBytes = old })
}

func (w *world) machine(k string) []string {
	return Machine(context.Background(), w.f, w.l, w.n, k, "/var/lib/kernel-swap")
}

func TestReadyMachine(t *testing.T) {
	w := ready(t)
	freeIs(t, need)
	if got := w.machine(kernel); len(got) != 0 {
		t.Errorf("reasons: %q", got)
	}
}

// "kernel-swap check" without a kernel still has to say what stops every swap here.
func TestMachineWithoutAKernel(t *testing.T) {
	w := ready(t)
	freeIs(t, need)
	if got := w.machine(""); len(got) != 0 {
		t.Errorf("reasons: %q", got)
	}
	w.f.Answer("criu --version", []byte("Version: 4.2\n"), nil)
	if got := w.machine(""); len(got) != 1 || !strings.Contains(got[0], "4.2") {
		t.Errorf("reasons: %q", got)
	}
	if got := w.machine("a/b"); len(got) != 2 {
		t.Errorf("reasons: %q", got)
	}
}

func TestMachineReasons(t *testing.T) {
	remove := func(path string) func(*testing.T, *world) {
		return func(t *testing.T, w *world) {
			if err := os.Remove(w.l.Path(path)); err != nil {
				t.Fatal(err)
			}
		}
	}
	write := func(path, text string) func(*testing.T, *world) {
		return func(t *testing.T, w *world) { w.write(t, path, text) }
	}
	tool := func(line string) func(*testing.T, *world) {
		return func(_ *testing.T, w *world) { w.f.Answer(line, nil, errors.New("not found")) }
	}
	criu := func(out string) func(*testing.T, *world) {
		return func(_ *testing.T, w *world) { w.f.Answer("criu --version", []byte(out), nil) }
	}
	type c struct {
		name  string
		plant func(*testing.T, *world)
		words []string
	}
	cases := []c{
		{"no kernel", remove("/boot/vmlinuz-" + kernel), []string{"vmlinuz-" + kernel}},
		{"no initramfs", remove("/boot/initramfs-" + kernel + ".img"), []string{"initramfs-" + kernel}},
		{"no config", remove("/boot/config-" + kernel), []string{"config-" + kernel}},
		{"a kernel without its modules", func(t *testing.T, w *world) {
			w.f.Answer("modprobe -S "+kernel+" -n -a overlay ", nil, errors.New("FATAL: Module overlay not found in directory /lib/modules/"+kernel))
		}, []string{kernel, "modules that the restore needs", "overlay not found"}},
		{"old criu", criu("Version: 4.2\n"), []string{"criu", "4.2", "4.3"}},
		{"much older criu", criu("Version: 3.19\n"), []string{"3.19"}},
		{"criu 5", criu("Version: 5.0\n"), []string{"criu", "5.0", "not tested"}},
		{"own nft table", func(_ *testing.T, w *world) {
			w.f.Answer("nft ", []byte(`{"nftables":[{"table":{"family":"inet","name":"firewalld"}}]}`), nil)
		}, []string{"host", "firewalld"}},
		{"NetworkPolicy", func(_ *testing.T, w *world) {
			w.f.Answer("iptables-legacy-save", []byte("*filter\n-A X -m set --match-set S src -j DROP\nCOMMIT\n"), nil)
		}, []string{"IP sets", "NetworkPolicy"}},
		{"volume of a storage driver", func(t *testing.T, w *world) {
			const target = "/var/lib/kubelet/pods/u/volumes/kubernetes.io~csi/pvc-1/mount"
			data, err := os.ReadFile(w.l.Path("/proc/self/mountinfo"))
			if err != nil {
				t.Fatal(err)
			}
			w.write(t, "proc/self/mountinfo", string(data)+"970 1 8:16 / /var/lib/kubelet/plugins/x/globalmount rw - ext4 /dev/sdb rw\n971 1 8:16 / "+target+" rw - ext4 /dev/sdb rw\n")
			w.n.Binds = append(w.n.Binds, node.Mount{Source: "/dev/sdb", Target: target, Type: "ext4", Root: "/"})
		}, []string{"pvc-1", "only k3s mounts", "globalmount"}},
		{"nft cannot be asked", tool("nft -j"), []string{"nft"}},
		{"odd criu", criu("hello"), []string{"criu", "version"}},
		{"selinux", write("sys/fs/selinux/enforce", "1"), []string{"SELinux", "enforcing"}},
		{"selinux at the next boot", write("etc/selinux/config", "# SELINUX=disabled\nSELINUX = Enforcing\nSELINUXTYPE=targeted\n"), []string{"/etc/selinux/config", "next boot"}},
		{"selinux by the command line", write("proc/cmdline", "ro enforcing=1\n"), []string{"enforcing=1", "next boot"}},
		{"no command line", remove("/proc/cmdline"), []string{"SELinux", "cannot tell"}},
		{"another runtime", remove("/var/lib/rancher/k3s/data/current/bin/runc"), []string{"/runc", "comes with k3s"}},
		{"another shim", remove("/var/lib/rancher/k3s/data/current/bin/containerd-shim-runc-v2"), []string{"containerd-shim-runc-v2"}},
		{"a limit on what a pod sends", func(_ *testing.T, w *world) {
			w.f.Answer(linkCommand, []byte(`[{"ifname":"eth0","qdisc":"mq"},{"ifname":"veth1","master":"cni0","qdisc":"tbf"}]`), nil)
		}, []string{"veth1", "tbf", "limits"}},
		{"a limit on what a pod gets", func(_ *testing.T, w *world) {
			w.f.Answer(linkCommand, []byte(`[{"ifname":"bwp5c2f","qdisc":"tbf"}]`), nil)
		}, []string{"bwp5c2f", "limits"}},
		{"the interfaces cannot be listed", tool(linkCommand), []string{"not found"}},
		{"nor read", func(_ *testing.T, w *world) { w.f.Answer(linkCommand, []byte("{"), nil) }, []string{"ip link"}},
		{"cgroup v1", remove("/sys/fs/cgroup/cgroup.controllers"), []string{"cgroup v1"}},
	}
	for _, name := range []string{"criu", "conntrack", "nft", "kexec", "tar"} {
		cases = append(cases, c{"no " + name, tool(name + " --version"), []string{name, "not found"}})
	}
	for _, o := range []string{"CONFIG_CHECKPOINT_RESTORE", "CONFIG_KEXEC_FILE", "CONFIG_NF_CT_NETLINK", "CONFIG_TIME_NS"} {
		cases = append(cases, c{"no " + o, func(t *testing.T, w *world) {
			data, _ := os.ReadFile(w.l.Path("/boot/config-" + kernel))
			text := strings.Replace(string(data), o+"=", "# "+o+" is not set ", 1)
			w.write(t, "boot/config-"+kernel, text)
		}, []string{o, kernel}})
	}
	for _, one := range cases {
		t.Run(one.name, func(t *testing.T) {
			w := ready(t)
			freeIs(t, need)
			one.plant(t, w)
			got := w.machine(kernel)
			if len(got) != 1 {
				t.Fatalf("want one reason: %q", got)
			}
			for _, word := range one.words {
				if !strings.Contains(got[0], word) {
					t.Errorf("%q does not say %q", got[0], word)
				}
			}
		})
	}
}

// The command line comes before the file, also for the next boot.
func TestSELinuxThatStaysOff(t *testing.T) {
	for name, files := range map[string][2]string{
		"off in the kernel":      {"ro selinux=0", "SELINUX=enforcing\n"},
		"permissive by the line": {"ro enforcing=0", "SELINUX=enforcing\n"},
		"permissive by the file": {"ro", "SELINUX=permissive\n#SELINUX=enforcing\n"},
		"on by default":          {"ro selinux=1", "SELINUX=disabled\n"},
	} {
		w := ready(t)
		freeIs(t, need)
		w.write(t, "proc/cmdline", files[0])
		w.write(t, "etc/selinux/config", files[1])
		if got := w.machine(kernel); len(got) != 0 {
			t.Errorf("%s: %q", name, got)
		}
	}
}

func TestInitrdName(t *testing.T) {
	w := ready(t)
	freeIs(t, need)
	os.Rename(w.l.Path("/boot/initramfs-"+kernel+".img"), w.l.Path("/boot/initrd.img-"+kernel))
	if got := w.machine(kernel); len(got) != 0 {
		t.Errorf("reasons: %q", got)
	}
}

func TestDisk(t *testing.T) {
	w := ready(t)
	freeIs(t, need-1)
	got := w.machine(kernel)
	if len(got) != 1 || !strings.Contains(got[0], "/var/lib/kernel-swap") || !strings.Contains(got[0], fmt.Sprint(need)) {
		t.Errorf("reasons: %q", got)
	}
}

// A figure that cannot be read must stop the swap, not count as nothing.
func TestDiskWhenItCannotBeKnown(t *testing.T) {
	for name, harm := range map[string]func(*world){
		"memory": func(w *world) { os.WriteFile(w.l.Path("/proc/9176/status"), []byte("State:\tS\n"), 0o600) },
		"processes": func(w *world) {
			os.Remove(w.l.Path("/sys/fs/cgroup/" + w.n.Pods[0].Containers[0].Cgroup + "/cgroup.procs"))
		},
		"shm":  func(w *world) { os.RemoveAll(w.l.Path(w.n.Shm[1].Target)) },
		"free": func(*world) { freeBytes = func(string) (uint64, error) { return 0, errors.New("no statfs") } },
	} {
		w := ready(t)
		freeIs(t, need)
		harm(w)
		if got := w.machine(kernel); len(got) != 1 || !strings.Contains(got[0], "disk") {
			t.Errorf("%s: %q", name, got)
		}
	}
}

// The folder for the images may not be there yet: the disk it will be on is asked.
func TestFreeBytesOfAFolderNotYetThere(t *testing.T) {
	n, err := freeBytes(t.TempDir() + "/a/b")
	if err != nil || n == 0 {
		t.Errorf("%d %v", n, err)
	}
}

func TestWarnings(t *testing.T) {
	const links = `[{"ifname":"eth0","link_type":"ether","addr_info":[{"local":"192.0.2.1"}]},
{"ifname":"tailscale0","link_type":"none","linkinfo":{"info_kind":"tun"},"addr_info":[{"local":"100.64.0.1"}]},
{"ifname":"wg0","link_type":"none","addr_info":[{"local":"10.9.9.1"}]}]`
	line := func(local, program string) string {
		return "0 0 " + local + " 198.51.100.7:5000 users:((\"" + program + "\",pid=1,fd=3))\n"
	}
	for name, c := range map[string]struct {
		sockets string
		want    string
	}{
		"plain":           {line("192.0.2.1:22", "sshd"), ""},
		"tunnel":          {line("192.0.2.1:22", "sshd") + line("100.64.0.1:22", "sshd-session"), "tailscale0"},
		"wireguard":       {line("[::ffff:10.9.9.1]:22", "sshd"), "wg0"},
		"another program": {line("100.64.0.1:80", "nginx"), ""},
	} {
		f := &run.Fake{}
		f.Answer("ss -H -t -n -p state established", []byte(c.sockets), nil)
		f.Answer("ip -j -d addr", []byte(links), nil)
		got := Warnings(context.Background(), f)
		if c.want == "" && len(got) != 0 || c.want != "" && (len(got) != 1 || !strings.Contains(got[0], c.want) || !strings.Contains(got[0], "pause")) {
			t.Errorf("%s: %q", name, got)
		}
	}
	for n := 1; n <= 2; n++ {
		f := &run.Fake{}
		f.Answer("ip -j -d addr", []byte(links), nil)
		f.FailNth(n, errors.New("broke"))
		if got := Warnings(context.Background(), f); len(got) != 1 || !strings.Contains(got[0], "cannot tell") {
			t.Errorf("call %d: %q", n, got)
		}
	}
}

func TestOldKernel(t *testing.T) {
	for release, ok := range map[string]bool{
		"5.14.0": true, "5.14.0-503.el9.x86_64": true, "6.1.0-9-amd64": true, "7.2.11-300.fc45.aarch64": true, "10.0": true,
		"5.13.19": false, "5.4.0-200-generic": false, "4.18.0": false, "5": false, "x.y": false, "vanilla": false,
	} {
		w := ready(t)
		says := slices.ContainsFunc(kernelReasons(w.l, release), func(r string) bool { return strings.Contains(r, "older than 5.14") })
		if says == ok {
			t.Errorf("%s: called old: %v", release, says)
		}
	}
}

func TestBadKernelName(t *testing.T) {
	w := ready(t)
	freeIs(t, need)
	for _, k := range []string{"../x", "a/b", ".."} {
		if got := w.machine(k); len(got) != 1 || !strings.Contains(got[0], "not a kernel release") {
			t.Errorf("%q: %q", k, got)
		}
	}
}
