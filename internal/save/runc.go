package save

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/abd-ulbasit/kernel-swap/internal/node"
	"github.com/abd-ulbasit/kernel-swap/internal/output"
	"github.com/abd-ulbasit/kernel-swap/internal/run"
)

// RuncRoot is where the runc that containerd's shim starts keeps its state. It is the shim's
// default, not below containerd's own state folder.
const RuncRoot = "/run/containerd/runc/k8s.io"

func runc(ctx context.Context, r run.Runner, l node.Layout, args ...string) ([]byte, error) {
	all := append([]string{"--root", l.Path(RuncRoot), "--systemd-cgroup"}, args...)
	return r.Run(ctx, nil, filepath.Join(l.Bin(), "runc"), all...)
}

// slowestStart is part of timeFor. Tests replace it.
var slowestStart = 10 * time.Minute

// timeFor is how long the save of so much memory may take. CRIU must never be killed while it works, so
// this is far more than it needs: 5 MB/s, and ten minutes on top.
func timeFor(bytes uint64) time.Duration {
	return slowestStart + time.Duration(bytes/5e6)*time.Second
}

// memoryOf is the memory that a cgroup uses now.
func memoryOf(l node.Layout, cgroup string) (uint64, error) {
	file := l.Path(filepath.Join("/sys/fs/cgroup", cgroup, "memory.current"))
	data, err := os.ReadFile(file)
	if err != nil {
		return 0, err
	}
	bytes, err := strconv.ParseUint(strings.TrimSpace(string(data)), 10, 63)
	if err != nil {
		return 0, fmt.Errorf("%s: %w", file, err)
	}
	return bytes, nil
}

// checkpoint saves one paused container. --leave-running leaves it as it is: paused.
//
// A cancel is heeded before it, never in the middle: CRIU holds the open connections in a state in
// which they do not work, and if it is killed nobody takes them out of it.
func (s saver) checkpoint(t target) error {
	if err := s.ctx.Err(); err != nil {
		return err
	}
	memory, err := memoryOf(s.l, t.c.Cgroup)
	if err != nil {
		return err
	}
	images := filepath.Join(s.dir, "images", t.c.ID)
	work := filepath.Join(s.dir, "work", t.c.ID)
	for _, dir := range []string{images, work} {
		if err := os.MkdirAll(dir, 0o700); err != nil {
			return err
		}
	}
	_, err = runc(run.WithLimit(context.WithoutCancel(s.ctx), timeFor(memory)), s.r, s.l, "checkpoint", "--leave-running", "--image-path", images,
		"--work-path", work, "--tcp-established", "--file-locks", t.c.ID)
	if err != nil {
		return failed{s.explain(t, filepath.Join(work, "dump.log"), err), err}
	}
	return nil
}

// output keeps the lines that wait for k3s in the container's pipes. A sandbox has none.
func (s saver) output(t target) error {
	for name, pipe := range map[string]string{"stdout": t.c.Stdout, "stderr": t.c.Stderr} {
		if pipe == "" {
			continue
		}
		file := filepath.Join(s.dir, output.File(t.c.ID, name))
		if err := os.MkdirAll(filepath.Dir(file), 0o700); err != nil {
			return err
		}
		if err := output.Keep(pipe, file); err != nil {
			return fmt.Errorf("pod %s, container %q: %w", t.pod, t.c.Name, err)
		}
	}
	return nil
}

// failed says in one line why a save failed. The command's own output is long and quotes the log.
type failed struct {
	text string
	err  error
}

func (f failed) Error() string { return f.text }
func (f failed) Unwrap() error { return f.err }

// explain reads CRIU's log and keeps a copy: the way back deletes the folder it is in.
func (s saver) explain(t target, log string, err error) string {
	text := fmt.Sprintf("save pod %s, container %q %s: ", t.pod, t.c.Name, t.c.ID)
	data, readErr := os.ReadFile(log)
	if readErr != nil {
		return text + err.Error() + "; no CRIU log: " + readErr.Error()
	}
	text += FirstError(log)
	if s.logDir == "" {
		return text
	}
	kept := filepath.Join(s.logDir, "criu-"+strings.ReplaceAll(t.pod, "/", "_")+"-"+t.c.ID[:min(12, len(t.c.ID))]+".log")
	if err := os.WriteFile(kept, data, 0o600); err != nil {
		return text + "; its log could not be kept: " + err.Error()
	}
	return text + "; the whole log is " + kept
}

// FirstError is the first line of a CRIU log that holds "Error".
func FirstError(log string) string {
	data, err := os.ReadFile(log)
	if err != nil {
		return "no CRIU log: " + err.Error()
	}
	for _, line := range strings.Split(string(data), "\n") {
		if strings.Contains(line, "Error") {
			return line
		}
	}
	return "no Error line in " + log
}
