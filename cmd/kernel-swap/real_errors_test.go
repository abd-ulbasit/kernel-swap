package main

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/abd-ulbasit/kernel-swap/internal/node"
	"github.com/abd-ulbasit/kernel-swap/internal/run"
)

// What the real machine hands to other programs. A wrong value here shows only on a node.
func TestSettingsForOtherPrograms(t *testing.T) {
	m, _ := newReal(t)
	if want := m.l.Path("/run/k3s/containerd/containerd.sock"); m.shims.Socket != want {
		t.Errorf("containerd socket %q, want %q", m.shims.Socket, want)
	}
	if got := env(m.l); !slices.Contains(got, "LIBMOUNT_FORCE_MOUNT2=always") {
		t.Errorf("env %q", got)
	}
}

// When /run cannot be looked into, k3s may have run.
func TestK3sRanWhenItCannotLook(t *testing.T) {
	m, _ := newReal(t)
	put(t, m.l.Path("/run"), "a file, so nothing below it can be looked at")
	if !m.K3sRan() {
		t.Error("said k3s did not run")
	}
}

// Guessing port 22 could lock out the owner of a machine that uses another one.
func TestHoldWithAPortFileThatCannotBeRead(t *testing.T) {
	m, f := newReal(t)
	must(t, os.MkdirAll(filepath.Join(m.logDir, "ssh-port"), 0o755))
	if err := m.Hold(t.Context()); err == nil || len(f.Calls()) != 0 {
		t.Errorf("%v, %q", err, lines(f))
	}
}

func TestSwapNeedsTheBootUnits(t *testing.T) {
	m, _ := newReal(t)
	reasons, err := m.MachineReasons(t.Context(), node.Node{}, "7.3")
	must(t, err)
	if !strings.Contains(strings.Join(reasons, "\n"), "kernel-swap prepare") {
		t.Errorf("nothing is prepared, and no reason says so: %q", reasons)
	}
}

func TestNoSwapIntoALinkedFolder(t *testing.T) {
	m, _ := newReal(t)
	must(t, os.MkdirAll(filepath.Dir(m.dir), 0o755))
	must(t, os.Symlink(t.TempDir(), m.dir))
	reasons, err := m.MachineReasons(t.Context(), node.Node{}, "7.3")
	must(t, err)
	if !strings.Contains(strings.Join(reasons, "\n"), "not a link") {
		t.Errorf("%q", reasons)
	}
}

func TestNoSwapAfterAWriteError(t *testing.T) {
	m, _ := newReal(t)
	put(t, m.l.Path("/run/kernel-swap/write-error"), "write everything on /data to the disk: no luck")
	reasons, err := m.MachineReasons(t.Context(), node.Node{}, "7.3")
	must(t, err)
	if !strings.Contains(strings.Join(reasons, "\n"), "/data to the disk: no luck. Only a normal reboot") {
		t.Errorf("%q", reasons)
	}
}

func TestPrepareStopsWhenTheReloadFails(t *testing.T) {
	m, f := newReal(t)
	f.Answer("systemctl daemon-reload", nil, boom)
	if err := m.prepare(t.Context(), someProgram(t, "x")); !errors.Is(err, boom) || len(f.Calls()) != 1 {
		t.Errorf("%v, %q", err, lines(f))
	}
}

// criuFails writes CRIU's log and fails, as a checkpoint does.
type criuFails struct{ run.Runner }

func (c criuFails) Run(ctx context.Context, stdin []byte, name string, args ...string) ([]byte, error) {
	if i := slices.Index(args, "--work-path"); i >= 0 {
		os.WriteFile(filepath.Join(args[i+1], "dump.log"), []byte("Error: no luck\n"), 0o600)
		return nil, boom
	}
	return c.Runner.Run(ctx, stdin, name, args...)
}

// The way back deletes CRIU's work folder, so only the copy beside the log says what went wrong.
func TestFailedSaveKeepsTheLogOfCRIU(t *testing.T) {
	m, f := newReal(t)
	m.r = criuFails{f}
	must(t, os.MkdirAll(m.dir, 0o700))
	must(t, os.MkdirAll(m.logDir, 0o700))
	put(t, m.l.Path("/run/containerd/runc/k8s.io/c1/state.json"), `{"config":{"mounts":[]}}`)
	put(t, m.l.Path("/sys/fs/cgroup/c1.scope/memory.current"), "4096\n")
	n := node.Node{Pods: []node.Pod{{Name: "db", HostNetwork: true, Containers: []node.Container{{ID: "c1", Cgroup: "c1.scope"}}}}}
	if err := m.Save(t.Context(), n); !errors.Is(err, boom) {
		t.Fatal(err)
	}
	if kept, _ := filepath.Glob(filepath.Join(m.logDir, "criu-*.log")); len(kept) != 1 {
		t.Errorf("kept logs: %q", kept)
	}
}

// A crash between mkdir and the marker leaves an empty folder. The next swap must take it over, or
// no swap would ever work again on that machine. A folder with somebody's files is left alone.
func TestNewImagesTakesOverAnEmptyFolder(t *testing.T) {
	m, _ := newReal(t)
	must(t, os.MkdirAll(m.dir, 0o700))
	must(t, m.NewImages())
	must(t, m.NewImages()) // with the images of an older swap
	must(t, os.Remove(filepath.Join(m.dir, ".kernel-swap")))
	must(t, os.WriteFile(filepath.Join(m.dir, "theirs"), nil, 0o600))
	if err := m.NewImages(); err == nil {
		t.Error("took a folder with other files")
	}
}

// Too little room was found only after the pods had been paused.
func TestTooLittleRoomIsAReason(t *testing.T) {
	m, _ := newReal(t)
	pods := node.Node{Pods: []node.Pod{{Name: "a"}}}
	defer func(old func(node.Layout, node.Node, string) error) { roomAtAll = old }(roomAtAll)
	roomAtAll = func(l node.Layout, n node.Node, dir string) error {
		if l != m.l || len(n.Pods) != 1 || dir != m.dir {
			t.Errorf("asked about %v %v %s", l, n, dir)
		}
		return boom
	}
	reasons, err := m.MachineReasons(t.Context(), pods, "7.3")
	if err != nil || !slices.Contains(reasons, "boom") {
		t.Errorf("%v, %q", err, reasons)
	}
}
