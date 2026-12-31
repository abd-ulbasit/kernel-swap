package save

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"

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

// checkpoint saves one paused container. --leave-running leaves it as it is: paused.
//
// A cancel is heeded before it, never in the middle: CRIU holds the open connections in a state in
// which they do not work, and if it is killed nobody takes them out of it.
func (s saver) checkpoint(t target) error {
	if err := s.ctx.Err(); err != nil {
		return err
	}
	images := filepath.Join(s.dir, "images", t.c.ID)
	work := filepath.Join(s.dir, "work", t.c.ID)
	for _, dir := range []string{images, work} {
		if err := os.MkdirAll(dir, 0o700); err != nil {
			return err
		}
	}
	_, err := runc(context.WithoutCancel(s.ctx), s.r, s.l, "checkpoint", "--leave-running", "--image-path", images,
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

// Resume makes the containers run again and puts runc's state files back. It goes on after an
// error and returns them all. It is fine to call it when nothing is paused.
func Resume(ctx context.Context, r run.Runner, l node.Layout, n node.Node, dir string) error {
	err := errors.Join(resumePaused(ctx, r, l, n), restoreStates(l, dir), cleanTables(ctx, r, n))
	if err != nil {
		return fmt.Errorf("resume the pods: %w", err)
	}
	return nil
}

func resumePaused(ctx context.Context, r run.Runner, l node.Layout, n node.Node) error {
	list := targets(n)
	paused, listErr := pausedIDs(ctx, r, l)
	var errs []error
	errs = append(errs, listErr)
	// One at a time: each error must be kept, and resuming is fast.
	for _, t := range list {
		// Without the list, try every one: a container left paused is worse than a needless error.
		if listErr == nil && !paused[t.c.ID] {
			continue
		}
		_, err := runc(ctx, r, l, "resume", t.c.ID)
		if err != nil && (listErr == nil || !strings.Contains(err.Error(), "not paused")) {
			errs = append(errs, fmt.Errorf("pod %s, container %s: %w", t.pod, t.c.ID, err))
		}
	}
	return errors.Join(errs...)
}

func pausedIDs(ctx context.Context, r run.Runner, l node.Layout) (map[string]bool, error) {
	data, err := runc(ctx, r, l, "list", "-f", "json")
	if err != nil {
		return nil, err
	}
	var list []struct{ ID, Status string }
	if err := json.Unmarshal(data, &list); err != nil {
		return nil, fmt.Errorf("read the list of runc: %w", err)
	}
	out := map[string]bool{}
	for _, c := range list {
		if c.Status == "paused" {
			out[c.ID] = true
		}
	}
	return out, nil
}

// restoreStates writes the saved originals back. A state file that is gone has no container left.
func restoreStates(l node.Layout, dir string) error {
	entries, err := os.ReadDir(filepath.Join(dir, "state"))
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	var errs []error
	errs = append(errs, err)
	for _, e := range entries {
		data, err := os.ReadFile(filepath.Join(dir, "state", e.Name()))
		if err != nil {
			errs = append(errs, err)
			continue
		}
		id := strings.TrimSuffix(e.Name(), ".json")
		errs = append(errs, Replace(l.Path(filepath.Join(RuncRoot, id, "state.json")), data))
	}
	return errors.Join(errs...)
}

// cleanTables removes the firewall tables CRIU can leave in a pod network (CRIU issue 2828).
func cleanTables(ctx context.Context, r run.Runner, n node.Node) error {
	var errs []error
	for _, p := range n.Pods {
		if p.HostNetwork {
			continue
		}
		enter := "--net=" + p.NetNS
		data, err := r.Run(ctx, nil, "nsenter", enter, "nft", "list", "tables")
		if err != nil {
			errs = append(errs, err)
			continue
		}
		for _, line := range strings.Split(string(data), "\n") {
			// "table <family> <name>"
			f := strings.Fields(line)
			if len(f) == 3 && strings.HasPrefix(f[2], "CRIU") {
				_, err := r.Run(ctx, nil, "nsenter", enter, "nft", "delete", "table", f[1], f[2])
				errs = append(errs, err)
			}
		}
	}
	return errors.Join(errs...)
}
