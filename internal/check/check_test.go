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
	w.f.Answer(askUnit("/var"), []byte(fromFstab), nil)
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
		"unix sockets": func(_ *testing.T, w *world) {
			w.f.Answer("nsenter --net="+w.n.Pods[1].NetNS+" ss -H -O -x", nil, errors.New("no ss"))
		},
		"unix socket output": func(_ *testing.T, w *world) {
			w.f.Answer("nsenter --net="+w.n.Pods[1].NetNS+" ss -H -O -x", []byte("u_str ESTAB 0 0 * 5 * x\n"), nil)
		},
		"machine's mounts": func(_ *testing.T, w *world) { os.Remove(w.l.Path("/proc/self/mountinfo")) },
		"config":           func(t *testing.T, w *world) { w.config(t, "{", "[") },
		"mounts":           func(_ *testing.T, w *world) { os.Remove(w.l.Path("/proc/9014/mountinfo")) },
	} {
		w := newWorld(t)
		noWait(t, nil)
		harm(t, w)
		want := "default/"
		if name == "machine's mounts" { // read once for all pods, so no pod is named
			want = "self/mountinfo"
		}
		if _, err := Pods(context.Background(), w.f, w.l, w.n); err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("%s: %v", name, err)
		}
	}
}
