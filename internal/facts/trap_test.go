package facts

import (
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/abd-ulbasit/kernel-swap/internal/node"
)

const nat = "-s 10.42.0.4 -d 10.43.0.1 -g 192.168.127.2 -q 10.42.0.4 -p tcp --sport 38730"

// Each silent fault of the design, planted in the test data, shows as these lines and no others.
func TestPlantedFaults(t *testing.T) {
	pgSS := func(w *world, t *testing.T) string {
		return nsenter(w.pod(t, "postgres").NetNS, "ss -H -O -t -u -a -n -i")
	}
	dnsSS := func(w *world, t *testing.T) string {
		return nsenter(w.pod(t, "coredns").NetNS, "ss -H -O -t -u -a -n -i")
	}
	pgIP := func(w *world, t *testing.T, what string) string {
		return nsenter(w.pod(t, "postgres").NetNS, "ip -j "+what)
	}
	pgCG := func(w *world, t *testing.T) string {
		return "sys/fs/cgroup/" + w.pod(t, "postgres").Containers[1].Cgroup
	}
	const dns = "pod/kube-system/coredns-7bdb69d5b6-wxfgc/"
	cases := []struct {
		name  string
		setup func(w *world, t *testing.T) // before the first take
		plant func(w *world, t *testing.T)
		want  []string // one per change, each a part of its key
	}{
		{name: "CPU weight back to 100", plant: func(w *world, t *testing.T) {
			w.write(t, pgCG(w, t)+"/cpu.weight", "100\n")
		}, want: []string{".scope/cpu.weight"}},
		{name: "pod level weight", plant: func(w *world, t *testing.T) {
			w.write(t, "sys/fs/cgroup/"+pgSlice+"/cpu.weight", "100\n")
		}, want: []string{pgKey + "cgroup/" + pgSlice + "/cpu.weight"}},
		{name: "shared level weight", plant: func(w *world, t *testing.T) {
			w.write(t, "sys/fs/cgroup/kubepods.slice/kubepods-burstable.slice/cpu.weight", "100\n")
		}, want: []string{"host/cgroup/kubepods.slice/kubepods-burstable.slice/cpu.weight"}},
		{name: "NAT port gone", plant: func(w *world, t *testing.T) {
			w.output(t, "conntrack -L -o save", nat, strings.Replace(nat, "-g 192.168.127.2 -q 10.42.0.4", "-r 10.43.0.1 -q 10.42.0.4", 1))
			w.output(t, "conntrack -L -o save", "--reply-port-src 6443 --reply-port-dst 38730", "--reply-port-src 443 --reply-port-dst 38730")
		}, want: []string{"host/nat/tcp/10.42.0.4:38730>10.43.0.1:443"}},
		{name: "translation inside a pod gone", setup: func(w *world, t *testing.T) {
			w.outputs[nsenter(w.pod(t, "svclb").NetNS, "conntrack -L -o save")] = snat
		}, plant: func(w *world, t *testing.T) {
			w.outputs[nsenter(w.pod(t, "svclb").NetNS, "conntrack -L -o save")] = ""
		}, want: []string{"/nat/tcp/10.42.0.9:1000>1.2.3.4:443"}},
		{name: "output to nowhere", setup: func(w *world, t *testing.T) { w.prints(t, "pipe:[17450]") },
			plant: func(w *world, t *testing.T) { w.prints(t, "/dev/null") },
			want:  []string{pgKey + "container/postgres/output/stdout"}},
		{name: "setting of the machine", setup: func(w *world, t *testing.T) { w.write(t, "proc/sys/vm/max_map_count", "262144\n") },
			plant: func(w *world, t *testing.T) { w.write(t, "proc/sys/vm/max_map_count", "65530\n") },
			want:  []string{"host/sysctl/vm.max_map_count"}},
		{name: "a file in memory lost its rights", setup: func(w *world, t *testing.T) { w.write(t, shmFile(t, w), "x") },
			plant: func(w *world, t *testing.T) { os.Chmod(w.l.Path(shmFile(t, w)), 0o600) },
			want:  []string{"/shm/PostgreSQL.1"}},
		{name: "NAT reply port changed", plant: func(w *world, t *testing.T) {
			w.output(t, "conntrack -L -o save", "--reply-port-dst 38730", "--reply-port-dst 1024")
		}, want: []string{"host/nat/tcp/10.42.0.4:38730>10.43.0.1:443"}},
		{name: "window of 4 bytes", plant: func(w *world, t *testing.T) {
			w.output(t, dnsSS(w, t), "rcv_wnd:", "rcv_wnd:4 was:")
		}, want: []string{dns + "tcp/"}},
		{name: "lost connection", plant: func(w *world, t *testing.T) {
			w.output(t, dnsSS(w, t), "ESTAB ", "TIME-WAIT ")
		}, want: []string{dns + "tcp/"}},
		{name: "lost listener", plant: func(w *world, t *testing.T) {
			w.output(t, pgSS(w, t), "0.0.0.0:5432", "0.0.0.0:5433")
		}, want: []string{"listen/0.0.0.0:5432", "listen/0.0.0.0:5433"}},
		{name: "one of two listeners on a port", setup: func(w *world, t *testing.T) {
			w.outputs[pgSS(w, t)] += "tcp LISTEN 0 1 0.0.0.0:5432 0.0.0.0:*\n"
		}, plant: func(w *world, t *testing.T) {
			w.output(t, pgSS(w, t), "tcp LISTEN 0 1 0.0.0.0:5432 0.0.0.0:*\n", "")
		}, want: []string{"listen/0.0.0.0:5432"}},
		{name: "mount missing", plant: func(w *world, t *testing.T) {
			dropLine(t, w, "proc/9014/mountinfo", " /dev/shm ")
		}, want: []string{pgKey + "container/postgres/mount/dev/shm"}},
		{name: "second mount on a target lost", setup: func(w *world, t *testing.T) {
			appendTo(t, w, "proc/9014/mountinfo", "9 9 0:9 / /dev/shm ro - tmpfs other rw\n")
		}, plant: func(w *world, t *testing.T) {
			dropLine(t, w, "proc/9014/mountinfo", " tmpfs other ")
		}, want: []string{"mount/dev/shm#2"}},
		{name: "mount became writable", plant: func(w *world, t *testing.T) {
			w.replace(t, "proc/9014/mountinfo", " / /proc rw,", " / /proc ro,")
		}, want: []string{"mount/proc"}},
		{name: "shm file missing", setup: func(w *world, t *testing.T) { w.write(t, shmFile(t, w), "hello") },
			plant: func(w *world, t *testing.T) { os.Remove(filepath.Join(w.l.Root, shmFile(t, w))) },
			want:  []string{pgKey + "shm/PostgreSQL.1"}},
		{name: "shm file changed, same size", setup: func(w *world, t *testing.T) { w.write(t, shmFile(t, w), "hello") },
			plant: func(w *world, t *testing.T) { w.write(t, shmFile(t, w), "hellO") },
			want:  []string{pgKey + "shm/PostgreSQL.1"}},
		{name: "lost process", plant: func(w *world, t *testing.T) {
			w.replace(t, pgCG(w, t)+"/cgroup.procs", "9176\n", "")
		}, want: []string{"container/postgres/process/50", "container/postgres/processes"}},
		{name: "another command line", plant: func(w *world, t *testing.T) {
			w.write(t, "proc/9176/cmdline", "postgres\x00")
		}, want: []string{"container/postgres/process/50"}},
		{name: "CPU offline", plant: func(w *world, t *testing.T) {
			w.write(t, "sys/devices/system/cpu/online", "0\n")
		}, want: []string{"host/cpus"}},
		{name: "another MAC", plant: func(w *world, t *testing.T) {
			w.output(t, pgIP(w, t, "addr"), `"link_type":"ether","address":"`, `"link_type":"ether","address":"00:`)
		}, want: []string{pgKey + "net/addr"}},
		{name: "another MTU", plant: func(w *world, t *testing.T) {
			w.output(t, pgIP(w, t, "addr"), `"mtu":1450`, `"mtu":1500`)
		}, want: []string{pgKey + "net/addr"}},
		{name: "route gone", plant: func(w *world, t *testing.T) {
			w.output(t, pgIP(w, t, "route"), `,{"dst":"10.42.0.0/16","gateway":"10.42.0.1","dev":"eth0","flags":[]}`, "")
		}, want: []string{pgKey + "net/route/2"}},
		{name: "firewall rule gone", plant: func(w *world, t *testing.T) {
			dropLine(t, w, "", "-A KUBE-FORWARD ")
		}, want: []string{"host/firewall/iptables-legacy filter/KUBE-FORWARD"}},
		{name: "firewall rules in another order", plant: func(w *world, t *testing.T) {
			lines := strings.Split(w.outputs["iptables-legacy-save"], "\n")
			i := slices.IndexFunc(lines, func(l string) bool { return strings.HasPrefix(l, "-A KUBE-FORWARD ") && !strings.Contains(l, "nfacct") })
			lines[i], lines[i+1] = lines[i+1], lines[i]
			w.outputs["iptables-legacy-save"] = strings.Join(lines, "\n")
		}, want: []string{"host/firewall/iptables-legacy filter/KUBE-FORWARD"}},
		{name: "firewall policy", plant: func(w *world, t *testing.T) {
			w.output(t, "iptables-legacy-save", ":FORWARD ACCEPT", ":FORWARD DROP")
		}, want: []string{"host/firewall/iptables-legacy filter/FORWARD"}},
		{name: "CLOSE-WAIT appears", plant: func(w *world, t *testing.T) {
			w.outputs[pgSS(w, t)] += "tcp CLOSE-WAIT 1 0 10.0.0.1:5432 10.0.0.2:9\n"
		}, want: []string{pgKey + "tcp/10.0.0.1:5432>10.0.0.2:9"}},
		{name: "UDP socket lost", setup: func(w *world, t *testing.T) {
			w.outputs[pgSS(w, t)] += "udp UNCONN 0 0 0.0.0.0:53 0.0.0.0:*\nudp ESTAB 0 0 10.0.0.1:40000 10.0.0.2:53\n"
		}, plant: func(w *world, t *testing.T) {
			w.output(t, pgSS(w, t), "udp UNCONN 0 0 0.0.0.0:53 0.0.0.0:*\n", "")
			w.output(t, pgSS(w, t), "udp ESTAB 0 0 10.0.0.1:40000 10.0.0.2:53\n", "")
		}, want: []string{"udp/0.0.0.0:53", "udp/10.0.0.1:40000>10.0.0.2:53"}},
		{name: "no window scale", plant: func(w *world, t *testing.T) {
			w.output(t, dnsSS(w, t), "wscale:9,9", "")
		}, want: []string{dns + "tcp/"}},
		{name: "no receive window", plant: func(w *world, t *testing.T) {
			w.output(t, dnsSS(w, t), "rcv_wnd:", "was:")
		}, want: []string{dns + "tcp/"}},
		{name: "another prefix length", plant: func(w *world, t *testing.T) {
			w.output(t, pgIP(w, t, "addr"), `"prefixlen":24`, `"prefixlen":16`)
		}, want: []string{pgKey + "net/addr"}},
		{name: "interface down", plant: func(w *world, t *testing.T) {
			w.output(t, pgIP(w, t, "addr"), `"BROADCAST","MULTICAST","UP",`, `"BROADCAST","MULTICAST",`)
		}, want: []string{pgKey + "net/addr"}},
		{name: "bridge down", plant: func(w *world, t *testing.T) {
			w.output(t, "ip -j addr show dev cni0", `"UP",`, "")
		}, want: []string{"host/net/cni0/addr"}},
		{name: "bridge with another MAC", plant: func(w *world, t *testing.T) {
			w.output(t, "ip -j addr show dev cni0", `"address":"`, `"address":"00:`)
		}, want: []string{"host/net/cni0/addr"}},
		{name: "rules of a pod lost", plant: func(w *world, t *testing.T) {
			w.outputs[svclbSave(w, t)] = ""
		}, want: []string{"net/firewall/iptables-nft filter/FORWARD", "net/firewall/iptables-nft nat/PREROUTING"}},
		{name: "a NAT rule of a pod changed", plant: func(w *world, t *testing.T) {
			w.output(t, svclbSave(w, t), "10.43.222.33:443", "10.43.222.34:443")
		}, want: []string{"net/firewall/iptables-nft nat/PREROUTING"}},
		{name: "a rule in another flavour", plant: func(w *world, t *testing.T) {
			w.outputs["ip6tables-nft-save"] = "*filter\n:INPUT DROP [0:0]\nCOMMIT\n"
		}, want: []string{"host/firewall/ip6tables-nft filter/INPUT"}},
		{name: "sysctl back to default", plant: func(w *world, t *testing.T) {
			p := w.pod(t, "svclb")
			w.output(t, fmt.Sprintf("nsenter --net=%s --ipc=/proc/%d/ns/ipc cat ", p.NetNS, p.Containers[0].Pid), "1\n", "0\n")
		}, want: []string{"sysctl/net.ipv4.ip_forward"}},
		{name: "token changed", setup: func(w *world, t *testing.T) { w.write(t, token(w, t)+"/..2026/token", "abc") },
			plant: func(w *world, t *testing.T) { w.write(t, token(w, t)+"/..2026/token", "abd") },
			want:  []string{pgKey + "volume/kubernetes.io~projected/"}},
		{name: "token link gone", setup: func(w *world, t *testing.T) {
			if err := os.Symlink("..2026", filepath.Join(w.l.Root, token(w, t), "..data")); err != nil {
				t.Fatal(err)
			}
		}, plant: func(w *world, t *testing.T) { os.Remove(filepath.Join(w.l.Root, token(w, t), "..data")) },
			want: []string{"/..data"}},
		{name: "UDP and finished NAT entries come and go", plant: func(w *world, t *testing.T) {
			w.outputs["conntrack -L -o save"] += "-A -t 9 -u SEEN_REPLY,ASSURED -s 10.0.0.1 -d 10.0.0.2 -r 10.0.0.3 -q 10.0.0.1 -p udp --sport 1 --dport 53 --reply-port-src 53 --reply-port-dst 1\n"
		}},
		{name: "source NAT entry dropped", setup: func(w *world, t *testing.T) {
			w.outputs["conntrack -L -o save"] += snat
		}, plant: func(w *world, t *testing.T) { w.output(t, "conntrack -L -o save", snat, "") },
			want: []string{"host/nat/tcp/10.42.0.9:1000>1.2.3.4:443"}},
		{name: "another source of a mount", plant: func(w *world, t *testing.T) {
			w.replace(t, "proc/9014/mountinfo", " - proc proc ", " - proc other ")
		}, want: []string{"mount/proc"}},
		{name: "another type of a mount", plant: func(w *world, t *testing.T) {
			w.replace(t, "proc/9014/mountinfo", " - proc proc ", " - sysfs proc ")
		}, want: []string{"mount/proc"}},
		{name: "another root of a mount", plant: func(w *world, t *testing.T) {
			w.replace(t, "proc/9014/mountinfo", " / /proc ", " /sys /proc ")
		}, want: []string{"mount/proc"}},
		{name: "a file hidden by the host's null device instead of the container's", plant: func(w *world, t *testing.T) {
			w.replace(t, "proc/9014/mountinfo", " /null /proc/keys rw,nosuid - tmpfs tmpfs rw,seclabel,size=65536k", " /null /proc/keys rw,nosuid - devtmpfs devtmpfs rw,size=4096k")
		}},
		{name: "a hidden file is seen again", plant: func(w *world, t *testing.T) {
			dropLine(t, w, "proc/9014/mountinfo", " /proc/keys ")
		}, want: []string{"mount/proc/keys"}},
		{name: "a hidden file shows a file called null", plant: func(w *world, t *testing.T) {
			w.replace(t, "proc/9014/mountinfo", " /null /proc/keys rw,nosuid - tmpfs ", " /null /proc/keys rw,nosuid - ext4 ")
		}, want: []string{"mount/proc/keys"}},
		{name: "a hidden file shows another device", plant: func(w *world, t *testing.T) {
			w.replace(t, "proc/9014/mountinfo", " /null /proc/keys ", " /kmsg /proc/keys ")
		}, want: []string{"mount/proc/keys"}},
		{name: "mount options the kernel words as it likes", plant: func(w *world, t *testing.T) {
			w.replace(t, "proc/9014/mountinfo", " - proc proc rw", " - proc proc rw,newoption")
		}},
		{name: "a nested process namespace", setup: func(w *world, t *testing.T) {
			w.write(t, "proc/9176/status", "NSpid:\t9176\t50\t1\n")
		}, plant: func(w *world, t *testing.T) { w.write(t, "proc/9176/status", "NSpid:\t9176\t50\t2\n") },
			want: []string{"process/50.1", "process/50.2"}},
		{name: "bytes that are no text", plant: func(w *world, t *testing.T) {
			w.write(t, "proc/9176/cmdline", "postgres: \xff\x00")
		}, want: []string{"container/postgres/process/50"}},
		{name: "things that change by themselves", plant: func(w *world, t *testing.T) {
			w.output(t, pgIP(w, t, "addr"), `"ifindex":2,"link_index":`, `"ifindex":7,"link_index":9`)
			w.output(t, "conntrack -L -o save", "-A -t ", "-A -m 5 -t 9")
			w.output(t, "iptables-legacy-save", ":INPUT ACCEPT [", ":INPUT ACCEPT [9")
			w.output(t, "iptables-legacy-save", "-A KUBE-FORWARD ", "[3:180] -A KUBE-FORWARD ")
			w.output(t, "iptables-legacy-save", "# Generated", "# Generated again")
			w.output(t, dnsSS(w, t), "bytes_sent:", "bytes_sent:9")
			w.replace(t, "proc/9014/mountinfo", "830 829 0:132 ", "930 929 0:232 ")
		}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			w := newWorld(t)
			if c.setup != nil {
				c.setup(w, t)
			}
			before := w.take(t)
			c.plant(w, t)
			expect(t, Compare(before, w.take(t)), c.want)
		})
	}
}

const snat = "-A -t 9 -u SEEN_REPLY,ASSURED -s 10.42.0.9 -d 1.2.3.4 -r 1.2.3.4 -n 192.168.127.2 -p tcp --sport 1000 --dport 443 --reply-port-src 443 --reply-port-dst 1000 --state ESTABLISHED\n"

func svclbSave(w *world, t *testing.T) string {
	return "nsenter --net=/run/netns/" + filepath.Base(w.pod(t, "svclb").NetNS) + " iptables-nft-save"
}

// token is the folder of the postgres pod's service account token.
func token(w *world, t *testing.T) string {
	t.Helper()
	for _, m := range w.n.Tmpfs {
		if strings.Contains(m.Target, w.pod(t, "postgres").UID) {
			return strings.TrimPrefix(m.Target, "/")
		}
	}
	t.Fatal("no tmpfs of postgres")
	return ""
}

// The list is written here again, so that a file dropped from the code is missed.
func TestEveryCgroupFile(t *testing.T) {
	for _, name := range []string{"cpu.weight", "cpu.max", "cpu.idle", "memory.max", "memory.high", "memory.low",
		"memory.min", "memory.swap.max", "memory.oom.group", "pids.max", "cpuset.cpus", "cpuset.mems", "cgroup.freeze"} {
		w := newWorld(t)
		file := "sys/fs/cgroup/" + w.pod(t, "postgres").Containers[1].Cgroup + "/" + name
		w.write(t, file, "1\n")
		before := w.take(t)
		w.write(t, file, "2\n")
		expect(t, Compare(before, w.take(t)), []string{".scope/" + name})
	}
}

func TestWindowLimit(t *testing.T) {
	for window, want := range map[string]string{"5": "ESTAB wscale:9,9 window small",
		"2047": "ESTAB wscale:9,9 window small", "2048": "ESTAB wscale:9,9"} {
		got, err := parseSS([]byte("tcp ESTAB 0 0 a:1 b:2 wscale:9,9 rcv_wnd:" + window + "\n"))
		if err != nil || got["tcp/a:1>b:2"] != want {
			t.Errorf("window %s: %q, %v", window, got["tcp/a:1>b:2"], err)
		}
	}
}

func TestAddedTwiceIsAnError(t *testing.T) {
	out := Facts{}
	if err := add(out, "k", "1"); err != nil {
		t.Fatal(err)
	}
	if err := add(out, "k", "2"); err == nil || out["k"] != "1" {
		t.Error(err, out)
	}
	for name, err := range map[string]error{
		"socket": second(parseSS([]byte("tcp ESTAB 0 0 a b\ntcp ESTAB 0 0 a b\n"))),
		"nat":    second(parseConntrack([]byte(snat + snat))),
	} {
		if err == nil {
			t.Errorf("%s twice: no error", name)
		}
	}
}

func second(_ map[string]string, err error) error { return err }

func expect(t *testing.T, got []Change, want []string) {
	t.Helper()
	if len(got) != len(want) {
		t.Fatalf("%d changes, want %d: %q", len(got), len(want), got)
	}
	for i, c := range got {
		if !strings.Contains(c.Key, want[i]) {
			t.Errorf("change %q, want %s", c, want[i])
		}
	}
}

// A new container ID shows in its own line. The cgroup scope carries the ID, so its lines move too.
func TestChangedContainerID(t *testing.T) {
	w := newWorld(t)
	before := w.take(t)
	i := slices.IndexFunc(w.n.Pods, func(p node.Pod) bool { return p.Name == "postgres-0" })
	c := &w.n.Pods[i].Containers[1]
	old, new := c.ID, strings.Repeat("ab", 32)
	oldScope := filepath.Join(w.l.Root, "sys/fs/cgroup", c.Cgroup)
	c.ID, c.Cgroup = new, strings.Replace(c.Cgroup, old, new, 1)
	if err := os.Rename(oldScope, strings.Replace(oldScope, old, new, 1)); err != nil {
		t.Fatal(err)
	}
	ids := 0
	for _, ch := range Compare(before, w.take(t)) {
		if ch.Key == pgKey+"container/postgres/id" && ch.Before == old && ch.After == new {
			ids++
		} else if !strings.Contains(ch.Key, old+".scope/") && !strings.Contains(ch.Key, new+".scope/") {
			t.Errorf("unexpected change %q", ch)
		}
	}
	if ids != 1 {
		t.Error("the ID line did not change")
	}
}

func dropLine(t *testing.T, w *world, path, part string) {
	t.Helper()
	text := w.outputs["iptables-legacy-save"]
	if path != "" {
		data, err := os.ReadFile(filepath.Join(w.l.Root, path))
		if err != nil {
			t.Fatal(err)
		}
		text = string(data)
	}
	lines := strings.Split(text, "\n")
	i := slices.IndexFunc(lines, func(l string) bool { return strings.Contains(l, part) && !strings.Contains(l, "nfacct") })
	if i < 0 {
		t.Fatalf("no line with %q", part)
	}
	text = strings.Join(slices.Delete(lines, i, i+1), "\n")
	if path == "" {
		w.outputs["iptables-legacy-save"] = text
	} else {
		w.write(t, path, text)
	}
}

func appendTo(t *testing.T, w *world, path, line string) {
	t.Helper()
	data, err := os.ReadFile(filepath.Join(w.l.Root, path))
	if err != nil {
		t.Fatal(err)
	}
	w.write(t, path, string(data)+line)
}
