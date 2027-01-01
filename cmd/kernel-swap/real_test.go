package main

import (
	"bytes"
	"context"
	"fmt"
	"net/netip"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/abd-ulbasit/kernel-swap/internal/facts"
	"github.com/abd-ulbasit/kernel-swap/internal/node"
	"github.com/abd-ulbasit/kernel-swap/internal/nudge"
	"github.com/abd-ulbasit/kernel-swap/internal/plan"
	"github.com/abd-ulbasit/kernel-swap/internal/run"
	"github.com/abd-ulbasit/kernel-swap/internal/save"
)

func must(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}

func put(t *testing.T, path, text string) {
	t.Helper()
	must(t, os.MkdirAll(filepath.Dir(path), 0o755))
	must(t, os.WriteFile(path, []byte(text), 0o600))
}

func get(path string) string {
	data, err := os.ReadFile(path)
	if err != nil {
		return err.Error()
	}
	return string(data)
}

func newReal(t *testing.T) (*real, *run.Fake) {
	f := &run.Fake{}
	m := newMachine(node.Layout{Root: t.TempDir()}, f, &bytes.Buffer{})
	put(t, m.l.Path("/proc/uptime"), "12.34 40.00\n")
	return m, f
}

func lines(f *run.Fake) []string {
	var out []string
	for _, c := range f.Calls() {
		out = append(out, c.Line())
	}
	return out
}

func TestPrepare(t *testing.T) {
	m, f := newReal(t)
	must(t, m.prepare(context.Background(), "/usr/local/bin/kernel-swap"))
	done := len(f.Calls())
	must(t, m.prepare(context.Background(), "/usr/local/bin/kernel-swap"))
	for _, line := range lines(f)[done:] {
		if !strings.HasPrefix(line, "systemctl is-enabled ") {
			t.Errorf("the second time there is nothing to do: %q", line)
		}
	}
	for _, unit := range []string{"kernel-swap-hold.service", "kernel-swap-boot.service"} {
		if !strings.Contains(get(m.l.Path("/etc/systemd/system/"+unit)), "/usr/local/bin/kernel-swap ") {
			t.Errorf("%s: %s", unit, get(m.l.Path("/etc/systemd/system/"+unit)))
		}
	}
	if get(m.l.Path("/etc/criu/runc.conf")) != "tcp-established\nfile-locks\n" {
		t.Error("runc.conf")
	}
	dropIn := get(m.l.Path("/etc/systemd/system/k3s.service.d/kernel-swap.conf"))
	if !strings.Contains(dropIn, "/usr/local/bin/kernel-swap discard") {
		t.Errorf("drop-in: %s", dropIn)
	}
	want := []string{"systemctl daemon-reload", "systemctl enable kernel-swap-boot.service kernel-swap-hold.service"}
	if !slices.Equal(lines(f)[:2], want) {
		t.Errorf("%q", lines(f))
	}
	if got := m.notPrepared(context.Background(), "/usr/local/bin/kernel-swap"); len(got) != 0 {
		t.Errorf("prepared, but: %q", got)
	}
}

func TestPrepareKeepsAnOtherConfig(t *testing.T) {
	m, f := newReal(t)
	put(t, m.l.Path("/etc/criu/runc.conf"), "shell-job\n")
	err := m.prepare(context.Background(), "/bin/ks")
	if err == nil || !strings.Contains(err.Error(), "runc.conf") || get(m.l.Path("/etc/criu/runc.conf")) != "shell-job\n" || len(f.Calls()) != 0 {
		t.Fatalf("%v, %q", err, lines(f))
	}
}

// Without the boot unit nothing would restore the pods after the jump.
func TestNotPrepared(t *testing.T) {
	m, f := newReal(t)
	if got := m.notPrepared(context.Background(), "/bin/ks"); len(got) == 0 {
		t.Fatal("nothing is installed")
	}
	must(t, m.prepare(context.Background(), "/bin/ks"))
	if got := m.notPrepared(context.Background(), "/other/ks"); len(got) == 0 {
		t.Error("the units start another program")
	}
	f.FailNth(len(f.Calls())+1, boom)
	if got := m.notPrepared(context.Background(), "/bin/ks"); len(got) != 1 {
		t.Errorf("not enabled: %q", got)
	}
}

// UDP entries are not restored, so they must not count.
func TestFactsSeeWhatIsRestored(t *testing.T) {
	f := &run.Fake{}
	f.Answer("conntrack", []byte("-A -p tcp -s 1\n-A -p udp -s 2\n"), nil)
	f.Answer("nsenter", []byte("-A -p tcp -s 1\n-A -p udp -s 2\n"), nil)
	r := asRestored{f}
	for line, want := range map[string]string{
		"conntrack -L": "-A -p tcp -s 1\n", "nsenter --net=x conntrack -L": "-A -p tcp -s 1\n",
		"nsenter --net=x ss": "-A -p tcp -s 1\n-A -p udp -s 2\n",
	} {
		words := strings.Fields(line)
		got, err := r.Run(context.Background(), nil, words[0], words[1:]...)
		if err != nil || string(got) != want {
			t.Errorf("%s: %q %v", line, got, err)
		}
	}
}

func TestLogResultAndImages(t *testing.T) {
	m, _ := newReal(t)
	m.Log("step %s", "one")
	m.Log("two")
	if got := get(filepath.Join(m.logDir, "log.txt")); got != "12.34 step one\n12.34 two\n" {
		t.Errorf("log %q", got)
	}
	want := result{Outcome: "ok", From: "a", To: "b", Facts: facts.Facts{"x": "y"}, When: time.Unix(5, 0).UTC()}
	must(t, m.Record(want))
	got, err := m.Last()
	if err != nil || got.Outcome != "ok" || got.Facts["x"] != "y" || !got.When.Equal(want.When) {
		t.Errorf("%+v %v", got, err)
	}

	if m.HasImages() {
		t.Error("no folder yet")
	}
	must(t, os.MkdirAll(filepath.Dir(m.dir), 0o755))
	must(t, m.NewImages())
	if !m.HasImages() {
		t.Error("made a folder")
	}
	put(t, filepath.Join(m.dir, "images/c/pages"), "x")
	put(t, filepath.Join(m.dir, "plan.json"), "x")
	put(t, filepath.Join(m.dir, "used"), "")
	put(t, filepath.Join(m.dir, "done"), "")
	must(t, m.DropImages())
	entries, _ := os.ReadDir(m.dir)
	var names []string
	for _, e := range entries {
		names = append(names, e.Name())
	}
	if !slices.Equal(names, []string{".kernel-swap", "done", "plan.json", "used"}) {
		t.Errorf("left %v", names)
	}
}

func TestOpenPlanUsesThisBoot(t *testing.T) {
	m, _ := newReal(t)
	put(t, m.l.Path("/proc/cmdline"), "ro quiet\n")
	put(t, m.l.Path("/proc/sys/kernel/osrelease"), "7.3\n")
	if _, err := m.OpenPlan(); err == nil || !strings.Contains(err.Error(), plan.ErrNone.Error()) {
		t.Fatalf("%v", err)
	}
	if k, err := m.Kernel(); k != "7.3" || err != nil {
		t.Fatalf("%q %v", k, err)
	}
}

func TestWaitAddress(t *testing.T) {
	m, f := newReal(t)
	m.patience = 300 * time.Millisecond
	put(t, filepath.Join(m.dir, "net.json"), `{"NodeAddrs":["192.168.1.2/24"]}`)
	f.Answer("ip -j addr", []byte(`[{"addr_info":[{"local":"192.168.1.2","prefixlen":24}]}]`), nil)
	must(t, m.WaitAddress(context.Background()))
	put(t, filepath.Join(m.dir, "net.json"), `{"NodeAddrs":["10.9.9.9/24"]}`)
	began := time.Now()
	if err := m.WaitAddress(context.Background()); err == nil || time.Since(began) < m.patience {
		t.Fatalf("%v after %v", err, time.Since(began))
	}
}

func TestHoldUsesTheSSHPort(t *testing.T) {
	m, f := newReal(t)
	must(t, m.Hold(context.Background()))
	m.sshPort = 2222
	must(t, m.Hold(context.Background()))
	// A later run without the flag, as the boot unit does, still knows the port.
	later := newMachine(m.l, f, &bytes.Buffer{})
	must(t, later.Hold(context.Background()))
	calls := f.Calls()
	for i, want := range []string{"dport 22 accept", "dport 2222 accept", "dport 2222 accept"} {
		if !strings.Contains(string(calls[i].Stdin), want) || !strings.Contains(string(calls[i].Stdin), `iifname "cni0" drop`) {
			t.Errorf("call %d: %s", i, calls[i].Stdin)
		}
	}
}

func TestLoadKernelAndSystemctl(t *testing.T) {
	m, f := newReal(t)
	put(t, m.l.Path("/proc/cmdline"), "BOOT_IMAGE=/x ro\n")
	put(t, m.l.Path("/boot/vmlinuz-7.3"), "k")
	put(t, m.l.Path("/boot/initramfs-7.3.img"), "i")
	id := strings.Repeat("a", 32)
	ctx := context.Background()
	must(t, m.LoadKernel(ctx, "7.3", id))
	must(t, m.UnloadKernel(ctx))
	must(t, m.StopK3s(ctx))
	must(t, m.StartK3s(ctx))
	got := lines(f)
	if !strings.HasSuffix(got[0], "--command-line=ro kernelswap.id="+id+" panic=10") ||
		!slices.Equal(got[1:], []string{"kexec -s -u", "systemctl stop k3s", "systemctl start k3s"}) {
		t.Errorf("%q", got)
	}
}

func TestLogGoesToTheConsole(t *testing.T) {
	m, _ := newReal(t)
	m.Log("step one")
	if _, err := os.Stat(m.l.Path("/dev/kmsg")); err == nil {
		t.Fatal("made a file where the kernel log should be")
	}
	put(t, m.l.Path("/dev/kmsg"), "")
	m.Log("step %s", "two")
	m.Log("a\nb")
	m.Log("%s", strings.Repeat("x", 5000))
	got := strings.SplitAfter(get(m.l.Path("/dev/kmsg")), "\n")
	if len(got) != 4 || got[0] != "<3>kernel-swap: step two\n" || got[1] != "<3>kernel-swap: a | b\n" || len(got[2]) > 1000 {
		t.Errorf("%q", got)
	}
	if !strings.HasPrefix(get(filepath.Join(m.logDir, "log.txt")), "12.34 step one\n12.34 step two\n") {
		t.Error("log.txt")
	}
}

func TestEarlyHoldAndRestoreLogTheirSteps(t *testing.T) {
	m, _ := newReal(t)
	if code := change(context.Background(), m, arguments{name: "hold"}, &bytes.Buffer{}); code != 0 {
		t.Fatal(code)
	}
	put(t, filepath.Join(m.dir, save.SettingsFile), "{}")
	m.Restore(context.Background(), &plan.Plan{})
	log := get(filepath.Join(m.logDir, "log.txt"))
	for _, want := range []string{" step early-hold\n", " step modules\n", " step state\n"} {
		if !strings.Contains(log, want) {
			t.Errorf("no %q in %q", want, log)
		}
	}
}

func TestNudgeGetsAddressesAndImages(t *testing.T) {
	m, f := newReal(t)
	var got string
	t.Cleanup(func() { sendNudge = nudge.Send })
	sendNudge = func(_ context.Context, _ run.Runner, own []netip.Addr, pods []nudge.Pod, images []string) (int, error) {
		got = fmt.Sprintf("%v %v %d %s", own, pods, len(images), filepath.Base(images[0]))
		return 7, nil
	}
	put(t, filepath.Join(m.dir, "images/c1/pages-1.img"), "x")
	net := `{"NodeAddrs":["192.168.1.2/24"],"Pods":[{"NetNS":"cni-a","Eth":{"Addrs":["10.42.0.9/24","10.42.0.8/24"]}},{"NetNS":"cni-b","Eth":{"Addrs":["10.42.0.10/24"]}}]}`
	put(t, filepath.Join(m.dir, "net.json"), net)
	if n, err := m.Nudge(context.Background()); err != nil || n != 7 || got != "[192.168.1.2] [{cni-a [10.42.0.9 10.42.0.8]} {cni-b [10.42.0.10]}] 1 c1" {
		t.Errorf("%d, %v, %s", n, err, got)
	}
	for bad, want := range map[string]string{"192.168.1.2/24": "address of the node", "10.42.0.9/24": "address of the pod in cni-a"} {
		put(t, filepath.Join(m.dir, "net.json"), strings.Replace(net, bad, "nonsense", 1))
		if _, err := m.Nudge(context.Background()); err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("%s: %v", want, err)
		}
	}
	// Now the real one, on a folder as CRIU leaves it: only the saved connections in it are read.
	sendNudge = nudge.Send
	put(t, filepath.Join(m.dir, "net.json"), net)
	if n, err := m.Nudge(context.Background()); n != 0 || err != nil || len(lines(f)) > 0 {
		t.Errorf("no saved connection: %d, %v, %q", n, err, lines(f))
	}
	put(t, filepath.Join(m.dir, "images/c1/tcp-stream-1.img"), "short")
	if _, err := m.Nudge(context.Background()); err == nil {
		t.Error("a broken saved connection: no error")
	}
}

// After the restore a program may have come to its end. Before a save that must not be.
func TestOnlyOneWayToReadTakesAnEndedProgram(t *testing.T) {
	root := t.TempDir()
	must(t, os.CopyFS(root, os.DirFS("../../internal/node/testdata/tree")))
	must(t, os.RemoveAll(filepath.Join(root, "proc/9014")))
	m := newMachine(node.Layout{Root: root}, &run.Fake{}, &bytes.Buffer{})
	if _, err := m.ReadRestored(); err != nil {
		t.Errorf("after the restore: %v", err)
	}
	if _, err := m.ReadNode(); err == nil {
		t.Error("before the save: nobody heard of it")
	}
}
