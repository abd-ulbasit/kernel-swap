package save

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"
)

func (w *world) save(o Options) error {
	return Save(context.Background(), w, w.l, w.n, w.dir, o)
}

func TestSaveOrderAndFlags(t *testing.T) {
	w := newWorld(t)
	w.sharing(t, "c3")
	put(t, w.statePath("c3"), state("/", "/data"))
	must(t, w.save(Options{Parallel: 2}))
	pauses, dumps := w.matching(" pause "), w.matching(" checkpoint ")
	if len(pauses) != 5 || len(dumps) != 5 || pauses[4] > dumps[0] {
		t.Fatalf("all must be paused before the first is saved: %q", w.calls)
	}
	if len(w.paused) != 5 || len(w.matching(" resume ")) != 0 {
		t.Fatalf("containers must stay paused: %v", w.paused)
	}
	want := "runc --root " + w.l.Path("/run/containerd/runc/k8s.io") + " --systemd-cgroup checkpoint --leave-running" +
		" --image-path " + w.dir + "/images/c1 --work-path " + w.dir + "/work/c1 --tcp-established --file-locks c1"
	if !slices.Contains(w.calls, want) {
		t.Errorf("no call %q in %q", want, w.calls)
	}
	if SharedIPC(w.dir, "c1") || !SharedIPC(w.dir, "c3") {
		t.Error("what the containers of a pod share is not with the one that uses it")
	}
	// Tars and the rest come after the last dump.
	for _, part := range []string{"tar ", "conntrack", "iptables-nft-save", "ip -j"} {
		if at := w.matching(part); len(at) == 0 || at[0] < dumps[4] {
			t.Errorf("%s before the dumps were done: %v %v", part, at, dumps)
		}
	}
	for _, want := range []string{
		"tar -C " + w.l.Path("/run/k3s/s1/shm") + " -cpf " + w.dir + "/shm.0.tar --sparse --numeric-owner --acls --xattrs --xattrs-include=* .",
		"tar -C " + w.l.Path("/var/lib/kubelet/pods/u/volumes/token") + " -cpf " + w.dir + "/tmpfs.0.tar --sparse --numeric-owner --acls --xattrs --xattrs-include=* .",
		"tar -C " + w.l.Path("/run/k3s/containerd") + " -cpf " + w.dir + "/run.tar --sparse --numeric-owner --acls --xattrs --xattrs-include=* --one-file-system .",
		"tar -C " + w.l.Path("/run/flannel") + " -cpf " + w.dir + "/flannel.tar --sparse --numeric-owner --acls --xattrs --xattrs-include=* .",
	} {
		if !slices.Contains(w.calls, want) {
			t.Errorf("no call %q in %q", want, w.calls)
		}
	}
}

func TestSaveFixesLinkedMountNames(t *testing.T) {
	w := newWorld(t)
	before := get(t, w.statePath("c2"))
	conf := `"org.criu.config=` + filepath.Join(w.dir, "criu.conf") + `"`
	linked := get(t, w.statePath("c1"))
	must(t, w.save(Options{}))
	got := get(t, w.statePath("c1"))
	for _, want := range []string{`"destination":"/run/secrets/token"`, "9223372036854775807", "<a&b>", `"bundle=/x"`, conf} {
		if !strings.Contains(got, want) {
			t.Errorf("state of c1 lacks %s: %s", want, got)
		}
	}
	if got := get(t, w.statePath("c2")); !strings.Contains(got, `"destination":"/var/run/secrets/token"`) || !strings.Contains(got, conf) {
		t.Errorf("state of c2, which has no such link: %s", got)
	}
	// Without it CRIU refuses a deleted file above 1 MiB that is still open.
	if text := get(t, filepath.Join(w.dir, "criu.conf")); text != "tcp-established\nfile-locks\nghost-limit 2G\n" {
		t.Errorf("criu.conf: %q", text)
	}
	if get(t, filepath.Join(w.dir, "state", "c1.json")) != linked {
		t.Error("no copy of the original")
	}
	must(t, Resume(context.Background(), w, w.l, w.dir))
	if get(t, w.statePath("c1")) != linked || get(t, w.statePath("c2")) != before || len(w.paused) != 0 {
		t.Error("resume did not put things back")
	}
}

func TestSaveWritesTheRest(t *testing.T) {
	w := newWorld(t)
	must(t, w.save(Options{}))
	ct := get(t, filepath.Join(w.dir, ConntrackFile))
	for _, want := range []string{"-g 192.168.1.2:6443 ", "-n 192.168.1.2:999 ", "--sport 4002"} {
		if !strings.Contains(ct, want) {
			t.Errorf("conntrack lacks %q:\n%s", want, ct)
		}
	}
	// TIME_WAIT without translation, loopback, SSH to the node, UDP.
	for _, not := range []string{"4003", "4004", "4005", "4006"} {
		if strings.Contains(ct, "--sport "+not) {
			t.Errorf("conntrack keeps %s:\n%s", not, ct)
		}
	}
	var net Net
	must(t, json.Unmarshal([]byte(get(t, filepath.Join(w.dir, NetFile))), &net))
	// The host's rules, and those inside each pod that has any.
	rules := net.Host["iptables-nft"]
	if strings.Contains(rules, "nfacct") || !strings.Contains(rules, "-A KUBE-FORWARD -j ACCEPT") {
		t.Errorf("host rules:\n%s", rules)
	}
	if got := net.Pods[0].Firewall["iptables-nft"]; !strings.Contains(got, "-A PREROUTING -j SVCLB-A") {
		t.Errorf("rules inside pod a: %q", got)
	}
	if len(net.Pods[1].Firewall) != 0 {
		t.Errorf("pod b has none: %v", net.Pods[1].Firewall)
	}
	net.Host, net.Pods[0].Firewall, net.Pods[1].Firewall = nil, nil, nil
	want := Net{
		Bridge:    Link{Name: "cni0", MAC: "aa:00:00:00:00:01", MTU: 1450, Addrs: []string{"10.42.0.1/24"}},
		NodeAddrs: []string{"192.168.1.2/24"},
	}
	for i, x := range []struct{ ns, host, ip, n string }{{"cni-a", "veth11", "10.42.0.5", "11"}, {"cni-b", "veth12", "10.42.0.6", "12"}} {
		want.Pods = append(want.Pods, PodNet{
			NetNS: x.ns,
			Eth:   Link{Name: "eth0", MAC: "bb:00:00:00:00:" + x.n, MTU: 1450, Addrs: []string{x.ip + "/24"}},
			Host:  Link{Name: x.host, MAC: "aa:00:00:00:00:" + x.n, MTU: 1450}, Hairpin: i == 0,
			Settings: map[string]string{"net.core.somaxconn": []string{"4096", "512"}[i]},
			Routes:   []string{"default via 10.42.0.1 dev eth0", "10.42.0.0/24 dev eth0 proto kernel scope link src 10.42.0.5"},
		})
	}
	if !reflect.DeepEqual(net, want) {
		t.Errorf("net:\n%+v\nwant\n%+v", net, want)
	}
	var cg map[string]string
	must(t, json.Unmarshal([]byte(get(t, filepath.Join(w.dir, CgroupFile))), &cg))
	if !reflect.DeepEqual(cg, map[string]string{"kubepods.slice/cpu.weight": "157", "kubepods.slice/p.slice/memory.max": "max"}) {
		t.Errorf("cgroups: %v", cg)
	}
	var binds []Bind
	must(t, json.Unmarshal([]byte(get(t, filepath.Join(w.dir, BindFile))), &binds))
	const pods = "/var/lib/kubelet/pods/u/"
	wantBinds := []Bind{
		{Source: "/var/lib/data x", Target: pods + "volumes/data", Dir: true},
		{Source: pods + "volumes/token/sub", Target: pods + "volume-subpaths/s", ReadOnly: true},
	}
	if !reflect.DeepEqual(binds, wantBinds) {
		t.Errorf("binds: %+v", binds)
	}
}

// The lines wait in the pipe until k3s reads them. The jump would throw them away.
func TestSaveKeepsWhatWasPrinted(t *testing.T) {
	w := newWorld(t)
	w.n.Pods[1].Containers[1].Stderr = ""
	must(t, w.save(Options{}))
	for file, want := range map[string]string{"c1.stdout": "c1 out\n", "c1.stderr": "c1 err\n", "c2.stdout": "c2 out\n"} {
		if got := get(t, filepath.Join(w.dir, "output", file)); got != want {
			t.Errorf("%s: %q", file, got)
		}
	}
	if _, err := os.Stat(filepath.Join(w.dir, "output", "s1.stdout")); err == nil {
		t.Error("a sandbox prints nothing")
	}
}

func TestSaveSaysWhosePipeIsGone(t *testing.T) {
	w := newWorld(t)
	before := originals(t, w)
	must(t, os.Remove(w.n.Pods[1].Containers[1].Stderr))
	err := w.save(Options{})
	if err == nil || !strings.Contains(err.Error(), "default/b") || !strings.Contains(err.Error(), "app") {
		t.Errorf("%v", err)
	}
	nothingLeft(t, w, before)
}

func nothingLeft(t *testing.T, w *world, originals map[string]string) {
	t.Helper()
	if len(w.paused) != 0 {
		t.Errorf("still paused: %v", w.paused)
	}
	for id, text := range originals {
		if get(t, w.statePath(id)) != text {
			t.Errorf("state of %s not put back", id)
		}
	}
	entries, err := os.ReadDir(w.dir)
	must(t, err)
	if len(entries) != 1 || entries[0].Name() != ".kernel-swap" {
		t.Errorf("left in the folder: %v", entries)
	}
}

func originals(t *testing.T, w *world) map[string]string {
	out := map[string]string{}
	for _, id := range []string{"s1", "c1", "s2", "c2"} {
		out[id] = get(t, w.statePath(id))
	}
	return out
}

func TestSaveFailsAtEveryCommand(t *testing.T) {
	full := newWorld(t)
	must(t, full.save(Options{Parallel: 1}))
	for k := 1; k <= len(full.calls); k++ {
		w := newWorld(t)
		was := originals(t, w)
		w.failAt = k
		if err := w.save(Options{Parallel: 1}); !errors.Is(err, boom) {
			t.Errorf("call %d (%s): %v", k, full.calls[k-1], err)
		}
		nothingLeft(t, w, was)
	}
}

func TestSaveNamesTheFailedContainer(t *testing.T) {
	w := newWorld(t)
	w.fail = "--file-locks c2"
	logs := t.TempDir()
	err := w.save(Options{LogDir: logs})
	kept := filepath.Join(logs, "criu-default_b-c2.log")
	for _, want := range []string{"default/b", "app", "c2", "Error (criu/x.c:1): no luck", kept} {
		if err == nil || !strings.Contains(err.Error(), want) {
			t.Fatalf("error lacks %q: %v", want, err)
		}
	}
	if !errors.Is(err, boom) || strings.Contains(err.Error(), "--file-locks") {
		t.Errorf("the cause is lost, or the whole command is shown: %v", err)
	}
	if data, err := os.ReadFile(kept); err != nil || !strings.Contains(string(data), "no luck") {
		t.Errorf("kept log: %q, %v", data, err)
	}
}

// A cancelled swap must still let the containers run again.
func TestSaveCancelledStillResumes(t *testing.T) {
	w := newWorld(t)
	was := originals(t, w)
	ctx, cancel := context.WithCancel(context.Background())
	w.fail, w.cancel = "checkpoint", cancel
	if err := Save(ctx, w, w.l, w.n, w.dir, Options{Parallel: 1}); err == nil {
		t.Fatal("no error")
	}
	nothingLeft(t, w, was)
}

func TestResumeGoesOnAfterErrors(t *testing.T) {
	w := newWorld(t)
	must(t, w.save(Options{}))
	w.fail = " resume s1"
	err := Resume(context.Background(), w, w.l, w.dir)
	if !errors.Is(err, boom) || len(w.paused) != 1 {
		t.Fatalf("%v, paused %v", err, w.paused)
	}
	var tables []string
	for _, c := range w.calls {
		if strings.Contains(c, "nft delete") {
			tables = append(tables, c)
		}
	}
	if len(tables) != 4 || tables[0] != "nsenter --net=/run/netns/cni-a nft delete table inet CRIU-123" ||
		tables[1] != "nsenter --net=/run/netns/cni-a nft delete table ip CRIU" {
		t.Errorf("tables: %q", tables)
	}
}

// Without the list, resume tries every container and still reports the trouble.
func TestResumeWithoutList(t *testing.T) {
	w := newWorld(t)
	must(t, w.save(Options{}))
	w.fail = " list -f json"
	if err := Resume(context.Background(), w, w.l, w.dir); !errors.Is(err, boom) || len(w.paused) != 0 {
		t.Fatalf("%v, paused %v", err, w.paused)
	}
}

func TestResolveDest(t *testing.T) {
	root := t.TempDir()
	rootfs := filepath.Join(root, "rootfs")
	must(t, os.MkdirAll(filepath.Join(rootfs, "var"), 0o755))
	must(t, os.MkdirAll(filepath.Join(rootfs, "a/b"), 0o755))
	must(t, os.Symlink("/run", filepath.Join(rootfs, "var/run")))
	must(t, os.Symlink("../a/b", filepath.Join(rootfs, "var/rel")))
	must(t, os.Symlink("../../../../..", filepath.Join(rootfs, "var/out")))
	must(t, os.Symlink("var/rel", filepath.Join(rootfs, "chain")))
	must(t, os.Symlink("loop", filepath.Join(rootfs, "loop")))
	for in, want := range map[string]string{
		"/var/run/x": "/run/x", "/var/rel": "/a/b", "/var/out/etc": "/etc", "/chain/c": "/a/b/c",
		"/var/../../..": "/", "/proc": "/proc", "/none/x": "/none/x",
	} {
		got, err := ResolveDest(rootfs, in)
		if err != nil || got != want {
			t.Errorf("%s: %q %v, want %q", in, got, err, want)
		}
	}
	if _, err := ResolveDest(rootfs, "/loop/x"); err == nil {
		t.Error("a loop must be an error")
	}
}

func TestEachStopsOrGoesOn(t *testing.T) {
	ran := 0
	fail := func(i int) error {
		ran++
		if i == 1 {
			panic("oh")
		}
		return nil
	}
	err := Each(1, []int{0, 1, 2, 3}, fail)
	if err == nil || !strings.Contains(err.Error(), "oh") || ran != 2 {
		t.Fatalf("%v after %d", err, ran)
	}
}
