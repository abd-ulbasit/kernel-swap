package shim

import (
	"context"
	"os"
	"path/filepath"
	"syscall"
	"testing"

	task "github.com/containerd/containerd/api/runtime/task/v3"
	"github.com/containerd/ttrpc"
)

// talkative is a task service whose program prints as soon as the task is created.
type talkative struct {
	*service
	pipe string
}

func (s talkative) Create(ctx context.Context, r *task.CreateTaskRequest) (*task.CreateTaskResponse, error) {
	f, err := os.OpenFile(s.pipe, os.O_WRONLY|syscall.O_NONBLOCK, 0)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	if _, err := f.WriteString("new line\n"); err != nil {
		return nil, err
	}
	return s.service.Create(ctx, r)
}

// The kept lines go into the pipe before the program runs, or the log is out of order.
func TestKeptLinesComeBeforeTheProgramsNextLine(t *testing.T) {
	f := newFixture(t)
	server, err := ttrpc.NewServer()
	if err != nil {
		t.Fatal(err)
	}
	task.RegisterTTRPCTaskService(server, talkative{f.s, f.stdout})
	socket := filepath.Join(f.dir, "u.sock")
	l, err := netListen(socket)
	if err != nil {
		t.Fatal(err)
	}
	go server.Serve(context.Background(), l)
	t.Cleanup(func() { server.Close() })
	f.put(t, "out", "unix://"+socket+"\n")
	f.put(t, "kept", "old line\n")

	x := Container{ID: "abc", Bundle: f.bundle, Stdout: f.stdout, Stderr: f.stderr, KeptStdout: filepath.Join(f.dir, "kept")}
	if _, err := f.c.Start(context.Background(), x); err != nil {
		t.Fatal(err)
	}
	fd, err := syscall.Open(f.stdout, syscall.O_RDWR|syscall.O_NONBLOCK, 0)
	if err != nil {
		t.Fatal(err)
	}
	defer syscall.Close(fd)
	buf := make([]byte, 100)
	n, err := syscall.Read(fd, buf)
	if err != nil {
		t.Fatal(err)
	}
	if got := string(buf[:n]); got != "old line\nnew line\n" {
		t.Errorf("the log reads %q", got)
	}
}
