package node

import (
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"syscall"
	"testing"
	"time"
)

const (
	pgSandbox = "d42f369ce21cb30f63dfe80169df813d1de8f09b95f2962fa42d7f7325ad3656"
	pg        = "34d50510392d3afec1b26108b957d72cb7e3becb68284272082d7aa4e27975e0"
	tasks     = "run/k3s/containerd/io.containerd.runtime.v2.task/k8s.io"
	pgIO      = "run/k3s/containerd/io.containerd.grpc.v1.cri/containers/" + pg + "/io"
)

// tree is a writable copy of the real node's folders.
func tree(t *testing.T) Layout {
	t.Helper()
	root := t.TempDir()
	if err := os.CopyFS(root, os.DirFS("testdata/tree")); err != nil {
		t.Fatal(err)
	}
	return Layout{Root: root}
}

func write(t *testing.T, l Layout, path, text string) {
	t.Helper()
	full := filepath.Join(l.Root, path)
	if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(full, []byte(text), 0o644); err != nil {
		t.Fatal(err)
	}
}

func fifo(t *testing.T, path string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := syscall.Mkfifo(path, 0o600); err != nil {
		t.Fatal(err)
	}
}

func mustRead(t *testing.T, l Layout) Node {
	t.Helper()
	n, err := Read(l)
	if err != nil {
		t.Fatal(err)
	}
	return n
}

func TestPodsAndContainers(t *testing.T) {
	l := tree(t)
	n := mustRead(t, l)
	var got []string
	for _, p := range n.Pods {
		line := p.Namespace + "/" + p.Name[:6] + ":"
		for _, c := range p.Containers {
			line += " " + c.Kind[:1] + "=" + c.Name
		}
		got = append(got, line)
	}
	want := []string{
		"default/podinf: s= c=podinfo",
		"default/postgr: s= c=postgres",
		"default/valkey: s= c=valkey",
		"kube-system/coredn: s= c=coredns",
		"kube-system/local-: s= c=local-path-provisioner",
		"kube-system/metric: s= c=metrics-server",
		"kube-system/svclb-: s= c=lb-tcp-443 c=lb-tcp-80",
		"kube-system/traefi: s= c=traefik",
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("pods:\n%s", strings.Join(got, "\n"))
	}
}

func TestPostgresPod(t *testing.T) {
	l := tree(t)
	p := mustRead(t, l).Pods[1]
	if p.UID != "d514f896-2fea-4e4e-92d9-f1c793442143" || p.HostNetwork ||
		p.NetNS != "/var/run/netns/cni-4178c733-c5bf-e67f-4838-866f04f0f2d5" {
		t.Errorf("pod: %+v", p)
	}
	c := p.Containers[1]
	want := Container{ID: pg, Kind: "container", Name: "postgres", Pid: 9014,
		Bundle: filepath.Join(l.Root, tasks, pg),
		Cgroup: "kubepods.slice/kubepods-besteffort.slice/kubepods-besteffort-podd514f896_2fea_4e4e_92d9_f1c793442143.slice/cri-containerd-" + pg + ".scope"}
	if c != want {
		t.Errorf("container:\n got %+v\nwant %+v", c, want)
	}
	if p.Containers[0].ID != pgSandbox || p.Containers[0].Pid != 6307 {
		t.Errorf("sandbox: %+v", p.Containers[0])
	}
}

func TestHostNetwork(t *testing.T) {
	l := tree(t)
	path := tasks + "/" + pgSandbox + "/config.json"
	data, err := os.ReadFile(filepath.Join(l.Root, path))
	if err != nil {
		t.Fatal(err)
	}
	text := strings.Replace(string(data), `"path":"/var/run/netns/cni-4178c733-c5bf-e67f-4838-866f04f0f2d5"`, `"path":""`, 1)
	write(t, l, path, text)
	if p := mustRead(t, l).Pods[1]; !p.HostNetwork || p.NetNS != "" {
		t.Errorf("pod: %+v", p)
	}
}

func TestMounts(t *testing.T) {
	n := mustRead(t, tree(t))
	got := [4]int{len(n.Overlays), len(n.Shm), len(n.Tmpfs), len(n.Binds)}
	if got != [4]int{17, 8, 7, 1} {
		t.Fatalf("overlays, shm, tmpfs, binds: %v", got)
	}
	b := n.Binds[0]
	if b.Type != "btrfs" || b.Source != "/dev/vda2" ||
		b.Root != "/var/lib/rancher/k3s/storage/pvc-2119c85d-1e93-4f92-9b70-bf5e155da503_default_postgres-data-postgres-0" ||
		b.Options != "rw,relatime,seclabel,compress=zstd:1,discard=async,space_cache=v2,subvolid=259,subvol=/var" {
		t.Errorf("bind: %+v", b)
	}
}

// A part of a tmpfs mounted somewhere else (subPath) must be bound again, not made new and empty.
func TestBindOrderAndSubPathOfTmpfs(t *testing.T) {
	l := tree(t)
	write(t, l, "proc/self/mountinfo",
		"1 0 0:1 /a /var/lib/kubelet/pods/u/z ro,relatime - btrfs /dev/vda2 rw,seclabel\n"+
			"2 0 0:2 /token /var/lib/kubelet/pods/u/a rw - tmpfs tmpfs rw\n"+
			"3 0 0:3 / /var/lib/kubelet/pods/u/with\\040space rw - tmpfs tmpfs rw,size=4k\n"+
			"4 0 0:3 / /var/lib/kubelet/podsother rw - tmpfs tmpfs rw\n")
	n := mustRead(t, l)
	want := []Mount{
		{Source: "/dev/vda2", Target: "/var/lib/kubelet/pods/u/z", Type: "btrfs", Options: "ro,relatime,seclabel", Root: "/a", Device: "0:1"},
		{Source: "tmpfs", Target: "/var/lib/kubelet/pods/u/a", Type: "tmpfs", Options: "rw", Root: "/token", Device: "0:2"},
	}
	if !reflect.DeepEqual(n.Binds, want) {
		t.Errorf("binds: %+v", n.Binds)
	}
	if len(n.Tmpfs) != 1 || n.Tmpfs[0].Target != "/var/lib/kubelet/pods/u/with space" {
		t.Errorf("tmpfs: %+v", n.Tmpfs)
	}
}

func TestPipesFromNewestFolder(t *testing.T) {
	for _, names := range [][2]string{{"999", "111"}, {"111", "999"}} { // the order of the names says nothing
		pipesFromNewest(t, names[0], names[1])
	}
}

func pipesFromNewest(t *testing.T, oldName, newName string) {
	t.Helper()
	l := tree(t)
	dir := filepath.Join(l.Root, pgIO)
	old, newest := filepath.Join(dir, oldName), filepath.Join(dir, newName)
	for _, d := range []string{old, newest} {
		fifo(t, filepath.Join(d, pg+"-stdout"))
		fifo(t, filepath.Join(d, pg+"-stderr"))
	}
	past := time.Now().Add(-time.Hour)
	for _, name := range []string{"-stdout", "-stderr"} {
		if err := os.Chtimes(filepath.Join(old, pg+name), past, past); err != nil {
			t.Fatal(err)
		}
	}
	// A health check that runs right now. Seen on real nodes: podinfo and postgres lost their log.
	time.Sleep(20 * time.Millisecond)
	fifo(t, filepath.Join(dir, "555", "62a293c26252-stdout"))
	write(t, l, pgIO+"/just-a-file", "")
	c := mustRead(t, l).Pods[1].Containers[1]
	if c.Stdout != filepath.Join(newest, pg+"-stdout") || c.Stderr != filepath.Join(newest, pg+"-stderr") {
		t.Errorf("pipes: %q %q", c.Stdout, c.Stderr)
	}
}

func TestPlainFileIsNotAPipe(t *testing.T) {
	l := tree(t)
	write(t, l, pgIO+"/1/"+pg+"-stdout", "")
	if c := mustRead(t, l).Pods[1].Containers[1]; c.Stdout != "" || c.Stderr != "" {
		t.Errorf("pipes: %q %q", c.Stdout, c.Stderr)
	}
}

func TestBrokenNodes(t *testing.T) {
	cases := []struct {
		name  string
		harm  func(l Layout)
		words []string
	}{
		{"process gone", func(l Layout) { os.RemoveAll(filepath.Join(l.Root, "proc/9014")) }, []string{"default/postgres-0", "gone", "9014"}},
		{"never started", func(l Layout) { os.Remove(filepath.Join(l.Root, tasks, pg, "init.pid")) }, []string{"default/postgres-0", "never started", "init.pid"}},
		{"pid taken by another", func(l Layout) {
			write(t, l, "proc/9014/cgroup", "0::/system.slice/sshd.service\n")
		}, []string{"default/postgres-0", "proc/9014/cgroup"}},
		{"bad config", func(l Layout) { write(t, l, tasks+"/"+pg+"/config.json", "{") }, []string{pg + "/config.json"}},
		{"no sandbox", func(l Layout) { os.RemoveAll(filepath.Join(l.Root, tasks, pgSandbox)) }, []string{"sandbox", pg}},
		{"bad pid", func(l Layout) { write(t, l, tasks+"/"+pg+"/init.pid", "x") }, []string{"init.pid"}},
		{"bad mountinfo", func(l Layout) { write(t, l, "proc/self/mountinfo", "1 2 3\n") }, []string{"proc/self/mountinfo"}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			l := tree(t)
			c.harm(l)
			_, err := Read(l)
			if err == nil {
				t.Fatal("no error")
			}
			for _, w := range c.words {
				if !strings.Contains(err.Error(), w) {
					t.Errorf("error %q does not say %q", err, w)
				}
			}
		})
	}
}

func TestLayout(t *testing.T) {
	l := Layout{Root: "/"}
	for got, want := range map[string]string{
		l.Tasks():     "/" + tasks,
		l.Sandboxes(): "/run/k3s/containerd/io.containerd.grpc.v1.cri/sandboxes",
		l.RuncState(): "/run/k3s/containerd/runc/k8s.io",
		l.Bin():       "/var/lib/rancher/k3s/data/current/bin",
		l.Path("/x"):  "/x",
	} {
		if got != want {
			t.Errorf("%s, want %s", got, want)
		}
	}
}

func FuzzMountinfo(f *testing.F) {
	data, err := os.ReadFile("testdata/tree/proc/self/mountinfo")
	if err != nil {
		f.Fatal(err)
	}
	f.Add(data)
	f.Add([]byte("1 0 0:1 / /a\\04 rw - t s o\\\n"))
	f.Fuzz(func(t *testing.T, data []byte) {
		mounts, err := ParseMountinfo(data)
		if err == nil && len(mounts) > strings.Count(string(data), "\n")+1 {
			t.Errorf("%d mounts from %q", len(mounts), data)
		}
	})
}

func FuzzConfig(f *testing.F) {
	data, err := os.ReadFile(filepath.Join("testdata/tree", tasks, pg, "config.json"))
	if err != nil {
		f.Fatal(err)
	}
	f.Add(data)
	f.Add([]byte(`{"linux":null}`))
	f.Fuzz(func(t *testing.T, data []byte) {
		s, err := parseSpec(data)
		if err == nil && (s.sandboxID == "" || (s.kind != "sandbox" && s.kind != "container")) {
			t.Errorf("accepted %+v", s)
		}
	})
}
