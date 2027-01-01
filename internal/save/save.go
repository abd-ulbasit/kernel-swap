// Package save pauses every container and writes to disk all that a new kernel needs to bring
// them back: the process images, shared memory, volumes held in memory, containerd's folders,
// and the network. The containers stay paused when it succeeds, so nothing changes after it.
// On any error they run again and no image is left.
// If it were wrong, a pod would be lost at the jump, or would stay frozen after a failed swap.
package save

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"

	"github.com/abd-ulbasit/kernel-swap/internal/node"
	"github.com/abd-ulbasit/kernel-swap/internal/run"
)

// Options of a save. Parallel is how many containers are saved at a time, 0 for the number of CPUs.
type Options struct {
	Parallel int
	LogDir   string // where CRIU's log of a failed container is kept, "": nowhere
}

// atOnce is how many containers are paused or resumed at a time.
const atOnce = 8

// pod and container together, so that an error can name both.
type target struct {
	pod string
	c   node.Container
}

func targets(n node.Node) []target {
	var out []target
	for _, p := range n.Pods {
		for _, c := range p.Containers {
			out = append(out, target{p.Namespace + "/" + p.Name, c})
		}
	}
	return out
}

// Save writes everything into dir, which plan.Create made.
func Save(ctx context.Context, r run.Runner, l node.Layout, n node.Node, dir string, o Options) error {
	if o.Parallel <= 0 {
		o.Parallel = runtime.NumCPU()
	}
	s := saver{ctx: ctx, r: r, l: l, n: n, dir: dir, logDir: o.LogDir}
	err := s.all(o.Parallel)
	if err == nil {
		return nil
	}
	// The way back must work even when the reason is that ctx was cancelled.
	undo := errors.Join(Resume(context.WithoutCancel(ctx), r, l, dir), empty(dir))
	return errors.Join(fmt.Errorf("save the pods into %s: %w", dir, err), undo)
}

type saver struct {
	ctx         context.Context
	r           run.Runner
	l           node.Layout
	n           node.Node
	dir, logDir string
}

func (s saver) all(parallel int) error {
	list := targets(s.n)
	if err := s.fixStates(list); err != nil {
		return err
	}
	pause := func(t target) error {
		_, err := runc(s.ctx, s.r, s.l, "pause", t.c.ID)
		if err != nil {
			return fmt.Errorf("pause pod %s, container %q %s: %w", t.pod, t.c.Name, t.c.ID, err)
		}
		return nil
	}
	if err := Each(atOnce, list, pause); err != nil {
		return err
	}
	if err := Each(parallel, list, s.checkpoint); err != nil {
		return err
	}
	if err := Each(atOnce, list, s.output); err != nil {
		return err
	}
	for _, step := range []func() error{s.ipcOnce, s.memoryMounts, s.folders, s.settings, s.conntrack, s.network, s.cgroups, s.pins, s.binds} {
		if err := step(); err != nil {
			return err
		}
	}
	return nil
}

// empty removes all that was written, and keeps the marker of the folder.
func empty(dir string) error {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return err
	}
	var errs []error
	for _, e := range entries {
		if e.Name() != ".kernel-swap" {
			errs = append(errs, os.RemoveAll(filepath.Join(dir, e.Name())))
		}
	}
	return errors.Join(errs...)
}
