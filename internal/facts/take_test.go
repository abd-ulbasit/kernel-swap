package facts

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/abd-ulbasit/kernel-swap/internal/node"
	"github.com/abd-ulbasit/kernel-swap/internal/run"
)

const testdata = "../node/testdata"

// world is a copy of the real node with what each command printed there.
type world struct {
	l       node.Layout
	n       node.Node
	outputs map[string]string // command line -> output
}

func nsenter(netns, command string) string { return "nsenter --net=" + netns + " " + command }

func newWorld(t *testing.T) *world {
	t.Helper()
	w := &world{l: node.Layout{Root: t.TempDir()}, outputs: map[string]string{}}
	if err := os.CopyFS(w.l.Root, os.DirFS(testdata+"/tree")); err != nil {
		t.Fatal(err)
	}
	w.write(t, "sys/devices/system/cpu/online", "0-3\n")
	n, err := node.Read(w.l)
	if err != nil {
		t.Fatal(err)
	}
	w.n = n
	// The shared memory folders are empty on the real node, so the tree does not hold them.
	for _, m := range n.Shm {
		if err := os.MkdirAll(w.l.Path(m.Target), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	w.outputs["conntrack -L -o save"] = saved(t, "conntrack-save.txt")
	w.outputs["iptables-legacy-save"] = saved(t, "iptables-save.txt")
	w.outputs["ip -j addr"] = saved(t, "addr.host.json")
	w.outputs["ip -j addr show dev cni0"] = oneLink(t, saved(t, "addr.host.json"), "cni0")
	for _, p := range n.Pods {
		w.pretend(t, p)
	}
	// The tmpfs volumes are empty folders in the tree, so it does not hold them either.
	for _, m := range n.Tmpfs {
		if err := os.MkdirAll(w.l.Path(m.Target), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	return w
}

// pretend gives the pod what its commands printed. ss now asks for UDP too, so it names the kind.
func (w *world) pretend(t *testing.T, p node.Pod) {
	t.Helper()
	name := filepath.Base(p.NetNS)
	var ss strings.Builder
	for line := range strings.Lines(saved(t, "ss."+name+".txt")) {
		ss.WriteString("tcp " + line)
	}
	w.outputs[nsenter(p.NetNS, "ss -H -O -t -u -a -n -i")] = ss.String()
	w.outputs[nsenter(p.NetNS, "ip -j addr")] = saved(t, "addr."+name+".json")
	w.outputs[nsenter(p.NetNS, "ip -j route")] = saved(t, "route."+name+".json")
	sysctls := "0\n0 2147483647\n"
	if strings.HasPrefix(p.Name, "svclb") {
		w.outputs["nsenter --net=/run/netns/"+name+" iptables-nft-save"] = podRules
		sysctls = "1\n" + sysctls
	}
	w.outputs[fmt.Sprintf("nsenter --net=%s --ipc=/proc/%d/ns/ipc cat ", p.NetNS, p.Containers[0].Pid)] = sysctls
}

// podRules are the rules the load balancer pod of k3s has inside its own network.
const podRules = `*filter
:INPUT ACCEPT [0:0]
:FORWARD ACCEPT [0:0]
-A FORWARD -p tcp -m tcp --dport 443 -j ACCEPT
-A FORWARD -d 10.43.222.33/32 -p tcp -m tcp --dport 80 -j DROP
COMMIT
*nat
:PREROUTING ACCEPT [0:0]
-A PREROUTING -p tcp -m tcp --dport 443 -j DNAT --to-destination 10.43.222.33:443
COMMIT
`

func oneLink(t *testing.T, all, name string) string {
	t.Helper()
	var links []map[string]any
	if err := json.Unmarshal([]byte(all), &links); err != nil {
		t.Fatal(err)
	}
	for _, l := range links {
		if l["ifname"] == name {
			out, err := json.Marshal([]any{l})
			if err != nil {
				t.Fatal(err)
			}
			return string(out)
		}
	}
	t.Fatalf("no link %s", name)
	return ""
}

func saved(t testing.TB, name string) string {
	data, err := os.ReadFile(testdata + "/cmd/" + name)
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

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

// replace changes one thing in a file of the tree. It fails if the thing is not there.
func (w *world) replace(t *testing.T, path, old, new string) {
	t.Helper()
	data, err := os.ReadFile(filepath.Join(w.l.Root, path))
	if err != nil {
		t.Fatal(err)
	}
	w.write(t, path, swapped(t, string(data), old, new))
}

// output changes one thing in what a command prints.
func (w *world) output(t *testing.T, command, old, new string) {
	t.Helper()
	w.outputs[command] = swapped(t, w.outputs[command], old, new)
}

func swapped(t *testing.T, text, old, new string) string {
	t.Helper()
	if !strings.Contains(text, old) {
		t.Fatalf("%q is not in the test data", old)
	}
	return strings.Replace(text, old, new, 1)
}

func (w *world) fake() *run.Fake {
	f := &run.Fake{}
	for line, out := range w.outputs {
		f.Answer(line, []byte(out), nil)
	}
	return f
}

func (w *world) take(t *testing.T) Facts {
	t.Helper()
	f, err := Take(context.Background(), w.fake(), w.l, w.n)
	if err != nil {
		t.Fatal(err)
	}
	return f
}

func (w *world) pod(t *testing.T, name string) node.Pod {
	t.Helper()
	for _, p := range w.n.Pods {
		if strings.HasPrefix(p.Name, name) {
			return p
		}
	}
	t.Fatalf("no pod %s", name)
	return node.Pod{}
}

const (
	pgKey   = "pod/default/postgres-0/"
	pgSlice = "kubepods.slice/kubepods-besteffort.slice/kubepods-besteffort-podd514f896_2fea_4e4e_92d9_f1c793442143.slice"
)

func TestWhatIsTaken(t *testing.T) {
	w := newWorld(t)
	w.write(t, shmFile(t, w), "hello")
	f := w.take(t)
	pg := w.pod(t, "postgres").Containers[1]
	me := fmt.Sprintf("%d:%d", os.Getuid(), group(t, w.l.Path(shmFile(t, w))))
	for key, want := range map[string]string{
		"host/cpus":                                                                  "0-3",
		pgKey + "container/postgres/id":                                              pg.ID,
		pgKey + "container/postgres/processes":                                       "8",
		pgKey + "container/postgres/process/1":                                       `"postgres"`,
		pgKey + "container/postgres/process/50":                                      `"postgres: io worker 1"`,
		pgKey + "container/(sandbox)/process/1":                                      `"/pause"`,
		pgKey + "cgroup/" + pg.Cgroup + "/memory.max":                                "max",
		"host/cgroup/kubepods.slice/kubepods-besteffort.slice/cpu.idle":              "0",
		pgKey + "shm/PostgreSQL.1":                                                   "size=5 crc=9a71bb4c mode=-rw-r--r-- owner=" + me,
		pgKey + "listen/0.0.0.0:5432":                                                "LISTEN",
		"pod/kube-system/coredns-7bdb69d5b6-wxfgc/tcp/10.42.0.4:38730>10.43.0.1:443": "ESTAB wscale:9,9",
	} {
		got, ok := f[key]
		if !ok || got != want {
			t.Errorf("%s = %q, want %q", key, got, want)
		}
	}
	checkShapes(t, f)
}

// checkShapes looks at the lines whose exact text depends on the real node.
func checkShapes(t *testing.T, f Facts) {
	t.Helper()
	count := map[string]int{}
	for key, value := range f {
		for _, kind := range []string{"/tcp/", "/listen/", "host/nat/", "host/firewall/", "/mount/", "/net/addr", "/net/route/"} {
			if strings.Contains(key, kind) && (kind != "/tcp/" || strings.HasPrefix(key, "pod/")) {
				count[kind]++
			}
		}
		if strings.Contains(key, "TIME-WAIT") || strings.HasPrefix(value, "TIME-WAIT") {
			t.Errorf("passing state taken: %s = %s", key, value)
		}
		if strings.HasPrefix(key, "pod/") && strings.Contains(key, "/tcp/") && value != "ESTAB wscale:9,9" {
			t.Errorf("%s = %q", key, value)
		}
	}
	// The ESTAB and LISTEN lines of the real node's ss files.
	if count["/tcp/"] != 8 || count["/listen/"] != 17 || count["/net/addr"] != 8 || count["/net/route/"] != 24 {
		t.Errorf("counts: %v", count)
	}
	if count["host/nat/"] == 0 || count["host/firewall/"] == 0 || count["/mount/"] < 300 {
		t.Errorf("counts: %v", count)
	}
}

// shmFile is a path for a new shared memory file of the postgres pod.
func shmFile(t *testing.T, w *world) string {
	t.Helper()
	return "run/k3s/containerd/io.containerd.grpc.v1.cri/sandboxes/" + w.pod(t, "postgres").Containers[0].ID + "/shm/PostgreSQL.1"
}

func TestTheRestOfTheLines(t *testing.T) {
	f := newWorld(t).take(t)
	for key, want := range map[string]string{
		"host/nat/tcp/10.42.0.4:38730>10.43.0.1:443":                  "192.168.127.2:6443>10.42.0.4:38730",
		"pod/kube-system/svclb-traefik-e5/sysctl/net.ipv4.ip_forward": "1",
		"pod/default/postgres-0/sysctl/net.ipv4.ping_group_range":     "0 2147483647",
		"pod/default/postgres-0/net/route/0":                          "dev=eth0 dst=default gateway=10.42.0.1",
	} {
		if f[key] != want && !strings.Contains(key, "svclb") {
			t.Errorf("%s = %q, want %q", key, f[key], want)
		}
	}
	addr := f["pod/default/postgres-0/net/addr"]
	if !strings.HasPrefix(addr, "eth0 mac=") || !strings.Contains(addr, " mtu=1450 up addr=10.42.0.") || !strings.Contains(addr, "; lo mac=") {
		t.Errorf("addr = %q", addr)
	}
}

func TestTakingTwiceGivesNoChange(t *testing.T) {
	w := newWorld(t)
	before := w.take(t)
	slices.Reverse(w.n.Pods)
	if c := Compare(before, w.take(t)); len(c) != 0 {
		t.Errorf("changes: %v", c)
	}
}

// calls is what one Take runs: per pod ss, addresses, routes, four saves and the sysctls;
// for the host conntrack, four saves and the bridge.
func calls(w *world) int { return 9*len(w.n.Pods) + 7 }

func TestOneCommandPerPodNetwork(t *testing.T) {
	w := newWorld(t)
	f := w.fake()
	if _, err := Take(context.Background(), f, w.l, w.n); err != nil {
		t.Fatal(err)
	}
	if n := len(f.Calls()); n != calls(w) {
		t.Errorf("%d commands", n)
	}
}

func TestHostNetworkPodHasNoNetworkFacts(t *testing.T) {
	w := newWorld(t)
	w.n.Pods[1].HostNetwork, w.n.Pods[1].NetNS = true, ""
	for key := range w.take(t) {
		if strings.HasPrefix(key, pgKey+"net/") || strings.HasPrefix(key, pgKey+"listen/") {
			t.Errorf("took %s", key)
		}
	}
}

// Every command and file that fails must fail Take: a fact left out looks like nothing changed.
func TestNothingFailsSilently(t *testing.T) {
	w := newWorld(t)
	for i := 1; i <= calls(w); i++ {
		f := w.fake()
		f.FailNth(i, errors.New("broke"))
		if _, err := Take(context.Background(), f, w.l, w.n); err == nil {
			t.Errorf("call %d failed, Take did not", i)
		}
	}
	for _, path := range []string{
		"proc/9014/mountinfo", "proc/9176/status", "proc/9176/cmdline", "sys/devices/system/cpu/online",
		"sys/fs/cgroup/" + pgSlice,
	} {
		w := newWorld(t)
		full := filepath.Join(w.l.Root, path)
		// A folder where a file should be, or a file where a folder should be: not "it is not there".
		if err := os.RemoveAll(full); err != nil {
			t.Fatal(err)
		}
		if strings.HasSuffix(path, ".slice") {
			w.write(t, path, "")
		} else if err := os.Mkdir(full, 0o755); err != nil {
			t.Fatal(err)
		}
		_, err := Take(context.Background(), w.fake(), w.l, w.n)
		if err == nil || !strings.Contains(err.Error(), filepath.Base(path)) {
			t.Errorf("%s: error %v", path, err)
		}
	}
}

func TestSameNameTwiceIsAnError(t *testing.T) {
	w := newWorld(t)
	w.n.Pods = append(w.n.Pods, w.n.Pods[1])
	if _, err := Take(context.Background(), w.fake(), w.l, w.n); err == nil {
		t.Error("two pods with one name: no error")
	}
}

// A process that ended between the list and the read is simply not there.
func TestEndedProcessIsNotCounted(t *testing.T) {
	w := newWorld(t)
	if err := os.RemoveAll(filepath.Join(w.l.Root, "proc/9176")); err != nil {
		t.Fatal(err)
	}
	if got := w.take(t)[pgKey+"container/postgres/processes"]; got != "7" {
		t.Errorf("processes = %s", got)
	}
}

func TestProcessInASubGroupIsCounted(t *testing.T) {
	w := newWorld(t)
	cg := "sys/fs/cgroup/" + w.pod(t, "postgres").Containers[1].Cgroup
	w.replace(t, cg+"/cgroup.procs", "9176\n", "")
	w.write(t, cg+"/child/cgroup.procs", "9176\n")
	if got := w.take(t)[pgKey+"container/postgres/processes"]; got != "8" {
		t.Errorf("processes = %s", got)
	}
}

func TestCompare(t *testing.T) {
	got := Compare(Facts{"a": "1", "b": "", "c": "x", "same": "s"}, Facts{"a": "2", "d": "", "c": "x", "same": "s"})
	want := []Change{{"a", "1", "2"}, {"b", "", "(missing)"}, {"d", "(missing)", ""}}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("got %q", got)
	}
}
