package facts

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/abd-ulbasit/kernel-swap/internal/run"
)

// The pods run while they are read: these are what one can do in between, by accident or not.

func group(t *testing.T, path string) uint32 {
	t.Helper()
	info, err := os.Lstat(path)
	if err != nil {
		t.Fatal(err)
	}
	return info.Sys().(*syscall.Stat_t).Gid
}

func openRoot(t *testing.T, dir string) *os.Root {
	t.Helper()
	root, err := os.OpenRoot(dir)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { root.Close() })
	return root
}

func TestPipeInThePlaceOfAFileDoesNotHang(t *testing.T) {
	dir := t.TempDir()
	if err := syscall.Mkfifo(filepath.Join(dir, "x"), 0o600); err != nil {
		t.Fatal(err)
	}
	got := make(chan string)
	root := openRoot(t, dir)
	go func() { // mode 0: it was a regular file when the folder was listed
		value, err := sum(root, "x", 0)
		if err != nil {
			value = err.Error()
		}
		got <- value
	}()
	select {
	case value := <-got:
		if !strings.HasPrefix(value, "not a file: p") {
			t.Errorf("%q", value)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("still waiting for somebody to write into the pipe")
	}
}

func TestLinkInThePlaceOfAFileIsNotFollowed(t *testing.T) {
	dir := t.TempDir()
	host := filepath.Join(dir, "host")
	if err := os.WriteFile(host, []byte("secret"), 0o600); err != nil {
		t.Fatal(err)
	}
	pod := filepath.Join(dir, "pod")
	for _, err := range []error{os.Mkdir(pod, 0o755), os.WriteFile(pod+"/own", nil, 0o600),
		os.Symlink(host, pod+"/out"), os.Symlink(dir, pod+"/folder")} {
		if err != nil {
			t.Fatal(err)
		}
	}
	root := openRoot(t, pod)
	for _, name := range []string{"out", "folder/host"} {
		if got, err := sum(root, name, 0); err == nil {
			t.Errorf("%s was read: %s", name, got)
		}
	}
	if got, err := sum(root, "out", os.ModeSymlink); err != nil || got != "link to "+host {
		t.Errorf("%q %v", got, err)
	}
}

// A program removes files whenever it likes. Only the folder itself has to be there.
func TestRemovedFileIsNoError(t *testing.T) {
	w := newWorld(t)
	taker := taker{t.Context(), w.fake(), w.l, w.n}
	dir := t.TempDir()
	// A folder that cannot be found when it is opened looks like one that was removed.
	if err := taker.tree(Facts{}, "x/", filepath.Join(dir, "none")); err == nil {
		t.Error("the folder is not there, and no error")
	}
	if !gone("x", os.ErrNotExist) || gone(".", os.ErrNotExist) || gone("x", os.ErrPermission) || gone("x", nil) {
		t.Error("gone")
	}
}

type panics struct{ run.Runner }

func (p panics) Run(ctx context.Context, in []byte, name string, args ...string) ([]byte, error) {
	if name == "nsenter" {
		panic("a bug while a pod is read")
	}
	return p.Runner.Run(ctx, in, name, args...)
}

// Nobody above can catch a panic in another goroutine: it would end the program with the pods down.
func TestPanicInAPodIsAnError(t *testing.T) {
	w := newWorld(t)
	if _, err := Take(t.Context(), panics{w.fake()}, w.l, w.n); err == nil || !strings.Contains(err.Error(), "panic: a bug") {
		t.Errorf("got %v", err)
	}
}

// The machine's own programs end with the old kernel. Their connections are no loss, whether they
// came through a service or not. A client somewhere else is.
func TestConnectionsOfTheMachineItselfDoNotCount(t *testing.T) {
	entry := func(client string) string {
		return "-A -t 9 -s " + client + " -d 192.168.127.2 -g 10.42.0.43 -n 10.42.0.1 -p tcp --sport 49542 --dport 80 --reply-port-src 8000 --reply-port-dst 33644 --state ESTABLISHED\n"
	}
	w := newWorld(t)
	w.outputs["conntrack -L -o save"] = entry("192.168.127.2") + entry("127.0.0.1") + entry("192.168.127.1")
	var got []string
	for key := range w.take(t) {
		if strings.HasPrefix(key, "host/nat/") {
			got = append(got, key)
		}
	}
	if len(got) != 1 || !strings.Contains(got[0], "/192.168.127.1:49542>") {
		t.Errorf("%q", got)
	}
	for _, bad := range []string{"", "{", "[]", `[{"ifname":"lo"}]`} {
		if _, err := addresses([]byte(bad)); err == nil {
			t.Errorf("%q is accepted", bad)
		}
	}
}

// prints links the standard output of postgres to what it writes to.
func (w *world) prints(t *testing.T, target string) {
	t.Helper()
	fd := w.l.Path(fmt.Sprintf("/proc/%d/fd/1", w.pod(t, "postgres").Containers[1].Pid))
	os.MkdirAll(filepath.Dir(fd), 0o755)
	os.Remove(fd)
	if err := os.Symlink(target, fd); err != nil {
		t.Fatal(err)
	}
}

// After a restore the pipe has another number.
func TestOutputIsOnlyItsKind(t *testing.T) {
	w := newWorld(t)
	w.prints(t, "pipe:[1]")
	before := w.take(t)
	w.prints(t, "pipe:[2]")
	if changes := Compare(before, w.take(t)); len(changes) > 0 || before[pgKey+"container/postgres/output/stdout"] != "pipe" {
		t.Errorf("%v, %q", changes, before[pgKey+"container/postgres/output/stdout"])
	}
}
