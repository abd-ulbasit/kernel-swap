package shim

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"time"

	task "github.com/containerd/containerd/api/runtime/task/v3"
	runcopts "github.com/containerd/containerd/api/types/runc/options"
	"github.com/containerd/ttrpc"
	"google.golang.org/protobuf/encoding/protowire"
	"google.golang.org/protobuf/proto"
)

// TestMain lets the test binary stand in for containerd-shim-runc-v2: it records how it was
// started and prints what the test prepared.
func TestMain(m *testing.M) {
	if dir := os.Getenv("LEFT_BEHIND"); dir != "" {
		stayUntilGone(dir)
		os.Exit(0)
	}
	if dir := os.Getenv("FAKE_SHIM"); dir != "" {
		cwd, _ := os.Getwd()
		record, _ := json.Marshal(map[string]any{"args": os.Args[1:], "cwd": cwd,
			"ttrpc": os.Getenv("TTRPC_ADDRESS"), "grpc": os.Getenv("GRPC_ADDRESS"), "ns": os.Getenv("NAMESPACE"),
			"reader": hasReader(filepath.Join(dir, "o"))})
		os.WriteFile(filepath.Join(dir, "record"), record, 0o600)
		if _, err := os.Stat(filepath.Join(dir, "hang")); err == nil {
			time.Sleep(time.Hour)
		}
		out, err := os.ReadFile(filepath.Join(dir, "out"))
		if err != nil {
			os.Stderr.WriteString("the fake shim fails\n")
			os.Exit(1)
		}
		os.Stdout.Write(out)
		if _, err := os.Stat(filepath.Join(dir, "leave")); err == nil {
			leaveBehind(dir)
		}
		os.Exit(0)
	}
	os.Exit(m.Run())
}

type service struct {
	task.TTRPCTaskService // the methods we do not call
	create                *task.CreateTaskRequest
	namespace             string
	createErr, startErr   error
	left                  time.Duration // of the time limit, when Create came
}

func (s *service) Create(ctx context.Context, r *task.CreateTaskRequest) (*task.CreateTaskResponse, error) {
	s.create = r
	if until, ok := ctx.Deadline(); ok {
		s.left = time.Until(until)
	}
	if md, ok := ttrpc.GetMetadata(ctx); ok {
		values, _ := md.Get("containerd-namespace-ttrpc")
		s.namespace = strings.Join(values, ",")
	}
	return &task.CreateTaskResponse{Pid: 7}, s.createErr
}

func (s *service) Start(context.Context, *task.StartRequest) (*task.StartResponse, error) {
	return &task.StartResponse{Pid: 4242}, s.startErr
}

type fixture struct {
	dir, bundle, address string
	stdout, stderr       string
	s                    *service
	c                    *Containerd
}

func newFixture(t *testing.T) *fixture {
	t.Helper()
	// Socket paths must be short.
	dir, err := os.MkdirTemp("", "s")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.RemoveAll(dir) })
	f := &fixture{dir: dir, bundle: filepath.Join(dir, "b"), stdout: filepath.Join(dir, "o"), stderr: filepath.Join(dir, "e"), s: &service{}}
	f.address = "unix://" + filepath.Join(dir, "t.sock")
	if err := os.MkdirAll(filepath.Join(f.bundle, "work"), 0o700); err != nil {
		t.Fatal(err)
	}
	for _, p := range []string{filepath.Join(f.bundle, "log"), f.stdout, f.stderr} {
		if err := syscall.Mkfifo(p, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	f.put(t, "b/options.json", `{"systemd_cgroup":true}`)
	f.put(t, "b/runtime", "io.containerd.runc.v2")
	f.put(t, "out", f.address+"\n")
	server, err := ttrpc.NewServer()
	if err != nil {
		t.Fatal(err)
	}
	task.RegisterTTRPCTaskService(server, f.s)
	l, err := netListen(filepath.Join(dir, "t.sock"))
	if err != nil {
		t.Fatal(err)
	}
	go server.Serve(context.Background(), l)
	t.Cleanup(func() { server.Close() })
	f.c = &Containerd{Bin: os.Args[0], Socket: "/run/k3s/containerd/containerd.sock", Env: []string{"FAKE_SHIM=" + dir}}
	t.Cleanup(func() { f.c.Close() })
	return f
}

func (f *fixture) put(t *testing.T, name, text string) {
	t.Helper()
	if err := os.WriteFile(filepath.Join(f.dir, name), []byte(text), 0o600); err != nil {
		t.Fatal(err)
	}
}

func (f *fixture) start(image string) (int, error) {
	return f.c.Start(context.Background(), Container{ID: "abc", Bundle: f.bundle, Image: image, Stdout: f.stdout, Stderr: f.stderr})
}

func TestStart(t *testing.T) {
	f := newFixture(t)
	pid, err := f.start("/img/abc")
	if err != nil || pid != 4242 {
		t.Fatalf("pid %d, %v", pid, err)
	}
	var record struct {
		Args                 []string
		Cwd, Ttrpc, Grpc, NS string
	}
	data, _ := os.ReadFile(filepath.Join(f.dir, "record"))
	json.Unmarshal(data, &record)
	want := "-namespace k8s.io -address /run/k3s/containerd/containerd.sock -publish-binary /bin/true -id abc start"
	real, _ := filepath.EvalSymlinks(f.bundle)
	if strings.Join(record.Args, " ") != want || record.Cwd != real && record.Cwd != f.bundle ||
		record.Ttrpc != "/run/k3s/containerd/containerd.sock.ttrpc" || record.Grpc != "/run/k3s/containerd/containerd.sock" || record.NS != "k8s.io" {
		t.Errorf("the shim was started with %+v", record)
	}
	r := f.s.create
	var o runcopts.Options
	if r.Options == nil || r.Options.TypeUrl != "containerd.runc.v1.Options" {
		t.Fatalf("options: %v", r.Options)
	}
	if err := proto.Unmarshal(r.Options.Value, &o); err != nil || !o.SystemdCgroup || o.BinaryName != "" {
		t.Errorf("options: %v %v", &o, err)
	}
	if r.ID != "abc" || r.Bundle != f.bundle || r.Checkpoint != "/img/abc" || r.Stdout != f.stdout || r.Stderr != f.stderr || f.s.namespace != "k8s.io" {
		t.Errorf("create: %v in %q", r, f.s.namespace)
	}
	boot, _ := os.ReadFile(filepath.Join(f.bundle, "bootstrap.json"))
	var b bootstrap
	if json.Unmarshal(boot, &b) != nil || b != (bootstrap{Version: 3, Address: f.address, Protocol: "ttrpc"}) {
		t.Errorf("bootstrap.json: %s", boot)
	}
	for name, text := range map[string]string{"options.json": `{"systemd_cgroup":true}`, "runtime": "io.containerd.runc.v2"} {
		if got, _ := os.ReadFile(filepath.Join(f.bundle, name)); string(got) != text {
			t.Errorf("%s changed: %s", name, got)
		}
	}
}

// What a program wrote while nobody listened must still be there for k3s, until Close.
func TestPipesAreHeldOpenAndNotRead(t *testing.T) {
	f := newFixture(t)
	if _, err := f.start(""); err != nil {
		t.Fatal(err)
	}
	for _, path := range []string{f.stdout, f.stderr, filepath.Join(f.bundle, "log")} {
		// A writer that does not wait can only open a pipe that has a reader.
		w, err := os.OpenFile(path, os.O_WRONLY|syscall.O_NONBLOCK, 0)
		if err != nil {
			t.Fatalf("%s has no reader: %v", path, err)
		}
		w.WriteString("a line\n")
		w.Close()
		r, err := os.OpenFile(path, os.O_RDONLY|syscall.O_NONBLOCK, 0)
		if err != nil {
			t.Fatal(err)
		}
		buf := make([]byte, 100)
		if n, _ := r.Read(buf); string(buf[:n]) != "a line\n" {
			t.Errorf("%s: the line is gone, read %q", path, buf[:n])
		}
		r.Close()
	}
	if err := f.c.Close(); err != nil {
		t.Fatal(err)
	}
	if w, err := os.OpenFile(f.stdout, os.O_WRONLY|syscall.O_NONBLOCK, 0); err == nil {
		w.Close()
		t.Error("still open after Close")
	}
}

// What it had printed before the jump comes first in its log.
func TestStartPutsKeptOutputBack(t *testing.T) {
	f := newFixture(t)
	f.put(t, "kept-out", "line 1\nhal")
	f.put(t, "kept-err", "oh\n")
	x := Container{ID: "abc", Bundle: f.bundle, Stdout: f.stdout, Stderr: f.stderr,
		KeptStdout: filepath.Join(f.dir, "kept-out"), KeptStderr: filepath.Join(f.dir, "kept-err")}
	if _, err := f.c.Start(context.Background(), x); err != nil {
		t.Fatal(err)
	}
	for pipe, want := range map[string]string{f.stdout: "line 1\nhal", f.stderr: "oh\n"} {
		r, err := os.OpenFile(pipe, os.O_RDWR|syscall.O_NONBLOCK, 0)
		if err != nil {
			t.Fatal(err)
		}
		r.SetReadDeadline(time.Now().Add(time.Second))
		buf := make([]byte, 100)
		if n, _ := r.Read(buf); string(buf[:n]) != want {
			t.Errorf("%s: %q, want %q", pipe, buf[:n], want)
		}
		r.Close()
	}
	x.KeptStderr = filepath.Join(f.dir, "none")
	if _, err := f.c.Start(context.Background(), x); err == nil || !strings.Contains(err.Error(), "none") {
		t.Errorf("a missing file: %v", err)
	}
}

func TestStartErrorsShowTheRestoreLog(t *testing.T) {
	for name, set := range map[string]func(*fixture){
		"create": func(f *fixture) { f.s.createErr = errors.New("boom") },
		"start":  func(f *fixture) { f.s.startErr = errors.New("boom") },
	} {
		f := newFixture(t)
		set(f)
		f.put(t, "b/work/restore.log", "(1) fine\n(2) Error (a): one\n(3) Error (b): two\n")
		_, err := f.start("/img")
		if err == nil || !strings.Contains(err.Error(), "boom") || !strings.Contains(err.Error(), "Error (a): one") ||
			!strings.Contains(err.Error(), "abc") {
			t.Errorf("%s: %v", name, err)
		}
	}
}

func TestStartRefuses(t *testing.T) {
	for name, spoil := range map[string]func(*testing.T, *fixture){
		"no options":     func(t *testing.T, f *fixture) { os.Remove(filepath.Join(f.bundle, "options.json")) },
		"unknown option": func(t *testing.T, f *fixture) { f.put(t, "b/options.json", `{"brand_new":1}`) },
		"shim fails":     func(t *testing.T, f *fixture) { os.Remove(filepath.Join(f.dir, "out")) },
		"no address":     func(t *testing.T, f *fixture) { f.put(t, "out", "hello") },
		"no pipe":        func(t *testing.T, f *fixture) { os.Remove(f.stdout) },
		"not a pipe": func(t *testing.T, f *fixture) {
			os.Remove(f.stdout)
			f.put(t, "o", "")
		},
	} {
		f := newFixture(t)
		spoil(t, f)
		if _, err := f.start(""); err == nil || f.s.create != nil {
			t.Errorf("%s: %v", name, err)
		}
	}
}

func TestStartHasATimeLimit(t *testing.T) {
	f := newFixture(t)
	f.put(t, "hang", "")
	f.c.Timeout = 500 * time.Millisecond
	began := time.Now()
	if _, err := f.start(""); err == nil || time.Since(began) > 10*time.Second {
		t.Fatalf("%v after %v", err, time.Since(began))
	}
}

func TestParseAddress(t *testing.T) {
	long := "unix:///run/containerd/s/" + strings.Repeat("0a", 32)
	binary := protowire.AppendTag(nil, 1, protowire.VarintType)
	binary = protowire.AppendVarint(binary, 3)
	binary = protowire.AppendTag(binary, 2, protowire.BytesType)
	binary = protowire.AppendString(binary, long)
	binary = protowire.AppendTag(binary, 3, protowire.BytesType)
	binary = protowire.AppendString(binary, "ttrpc")
	for name, in := range map[string]string{
		"old":            long + "\n",
		"json":           `{"version":3,"address":"` + long + `","protocol":"ttrpc"}`,
		"protobuf":       string(binary),
		"inside garbage": "\x00\xffz" + long + "Zjunk",
	} {
		got, err := parseAddress([]byte(in))
		if err != nil || got != long {
			t.Errorf("%s: %q %v", name, got, err)
		}
	}
	for _, in := range []string{"", "tcp://x", `{"version":2,"address":"unix:///a","protocol":"ttrpc"}`,
		`{"version":3,"address":"unix:///a","protocol":"grpc"}`, `{"version":3}`, "junk unix://short"} {
		if got, err := parseAddress([]byte(in)); err == nil {
			t.Errorf("%q: got %q", in, got)
		}
	}
}

func FuzzParseAddress(f *testing.F) {
	f.Add([]byte("unix:///run/containerd/s/abc"))
	f.Add([]byte(`{"version":3,"address":"unix:///a","protocol":"ttrpc"}`))
	f.Add([]byte{0x12, 0x09, 'u', 'n', 'i', 'x', ':', '/', '/', '/', 'a'})
	f.Fuzz(func(t *testing.T, data []byte) {
		got, err := parseAddress(data)
		if err == nil && !strings.HasPrefix(got, "unix:///") {
			t.Fatalf("%q", got)
		}
	})
}

// containerd makes the log pipe only in the bundle that started the shim. A container that joins
// its sandbox's shim has none.
func TestStartWithoutLogPipe(t *testing.T) {
	f := newFixture(t)
	os.Remove(filepath.Join(f.bundle, "log"))
	if pid, err := f.start("/img"); err != nil || pid != 4242 {
		t.Fatalf("%d %v", pid, err)
	}
}
