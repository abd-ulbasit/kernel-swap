package facts

import (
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
		return nsenter(w.pod(t, "postgres").NetNS, "ss -H -O -t -a -n -i")
	}
	dnsSS := func(w *world, t *testing.T) string { return nsenter(w.pod(t, "coredns").NetNS, "ss -H -O -t -a -n -i") }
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
			w.outputs[pgSS(w, t)] += "LISTEN 0 1 0.0.0.0:5432 0.0.0.0:*\n"
		}, plant: func(w *world, t *testing.T) {
			w.output(t, pgSS(w, t), "LISTEN 0 1 0.0.0.0:5432 0.0.0.0:*\n", "")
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
		}, want: []string{"host/firewall/ip filter/KUBE-FORWARD"}},
		{name: "firewall rules in another order", plant: func(w *world, t *testing.T) {
			lines := strings.Split(w.outputs["iptables-save"], "\n")
			i := slices.IndexFunc(lines, func(l string) bool { return strings.HasPrefix(l, "-A KUBE-FORWARD ") })
			lines[i], lines[i+1] = lines[i+1], lines[i]
			w.outputs["iptables-save"] = strings.Join(lines, "\n")
		}, want: []string{"host/firewall/ip filter/KUBE-FORWARD"}},
		{name: "firewall policy", plant: func(w *world, t *testing.T) {
			w.output(t, "iptables-save", ":FORWARD ACCEPT", ":FORWARD DROP")
		}, want: []string{"host/firewall/ip filter/FORWARD"}},
		{name: "things that change by themselves", plant: func(w *world, t *testing.T) {
			w.output(t, pgIP(w, t, "addr"), `"ifindex":2,"link_index":`, `"ifindex":7,"link_index":9`)
			w.output(t, "conntrack -L -o save", "-A -t ", "-A -m 5 -t 9")
			w.output(t, "iptables-save", ":INPUT ACCEPT [", ":INPUT ACCEPT [9")
			w.output(t, "iptables-save", "-A KUBE-FORWARD ", "[3:180] -A KUBE-FORWARD ")
			w.output(t, "iptables-save", "# Generated", "# Generated again")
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
	text := w.outputs["iptables-save"]
	if path != "" {
		data, err := os.ReadFile(filepath.Join(w.l.Root, path))
		if err != nil {
			t.Fatal(err)
		}
		text = string(data)
	}
	lines := strings.Split(text, "\n")
	i := slices.IndexFunc(lines, func(l string) bool { return strings.Contains(l, part) })
	if i < 0 {
		t.Fatalf("no line with %q", part)
	}
	text = strings.Join(slices.Delete(lines, i, i+1), "\n")
	if path == "" {
		w.outputs["iptables-save"] = text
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
