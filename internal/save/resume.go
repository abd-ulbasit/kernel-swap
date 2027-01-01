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
	"github.com/abd-ulbasit/kernel-swap/internal/patient"
	"github.com/abd-ulbasit/kernel-swap/internal/run"
)

// Resume makes every paused container of the machine run again and puts runc's state files back. It
// goes on after an error and returns them all. It is fine to call it when nothing is paused.
//
// It asks runc who is paused, and needs no list of pods. A swap may have been killed, and one container
// may have ended since: then the node cannot be read as a whole, and all others would stay frozen.
func Resume(ctx context.Context, r run.Runner, l node.Layout, dir string) error {
	err := errors.Join(waitForSavers(ctx, l), resumePaused(ctx, r, l), statesBack(ctx, l, dir), cleanTables(ctx, r, l))
	if err != nil {
		return fmt.Errorf("resume the pods: %w", err)
	}
	return nil
}

func resumePaused(ctx context.Context, r run.Runner, l node.Layout) error {
	list, listErr := pausedIDs(ctx, r, l)
	errs := []error{listErr}
	if listErr != nil {
		// Without the list, try every one: a container left paused is worse than a needless error.
		folders, err := os.ReadDir(l.Path(RuncRoot))
		errs = append(errs, err)
		for _, f := range folders {
			list = append(list, f.Name())
		}
	}
	// One at a time: each error must be kept, and resuming is fast.
	for _, id := range list {
		_, err := runc(ctx, r, l, "resume", id)
		if err != nil && (listErr == nil || !strings.Contains(err.Error(), "not paused")) {
			errs = append(errs, fmt.Errorf("container %s: %w", id, err))
		}
	}
	return errors.Join(append(errs, nonePaused(ctx, r, l))...)
}

// nonePaused looks once more: the caller ends the whole swap on our word.
func nonePaused(ctx context.Context, r run.Runner, l node.Layout) error {
	list, err := pausedIDs(ctx, r, l)
	if err == nil && len(list) > 0 {
		err = fmt.Errorf("still paused: %s", strings.Join(list, " "))
	}
	return err
}

func pausedIDs(ctx context.Context, r run.Runner, l node.Layout) ([]string, error) {
	data, err := runc(ctx, r, l, "list", "-f", "json")
	if err != nil {
		return nil, err
	}
	var list []struct{ ID, Status string }
	if err := json.Unmarshal(data, &list); err != nil {
		return nil, fmt.Errorf("read the list of runc: %w", err)
	}
	var out []string
	for _, c := range list {
		if c.Status == "paused" {
			out = append(out, c.ID)
		}
	}
	return out, nil
}

// readState is a variable so that a test can have a disk that does not answer.
var readState = os.ReadFile

// statesBack does not wait for ever for the disk with the copies. The pods run already, but their traffic
// opens only after this.
func statesBack(ctx context.Context, l node.Layout, dir string) error {
	return patient.Ask(ctx, l, dir, "put the state files of runc back", patient.Grace, func(ctx context.Context, _ func()) error {
		return restoreStates(ctx, l, dir)
	})
}

// restoreStates writes the saved originals back, for those containers that are still there. Once nobody
// waits for it any more it writes none: k3s may have changed its containers by then.
func restoreStates(ctx context.Context, l node.Layout, dir string) error {
	entries, err := os.ReadDir(filepath.Join(dir, "state"))
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	var errs []error
	errs = append(errs, err)
	for _, e := range entries {
		data, err := readState(filepath.Join(dir, "state", e.Name()))
		if err != nil {
			errs = append(errs, err)
			continue
		}
		if err := ctx.Err(); err != nil {
			return errors.Join(append(errs, err)...)
		}
		file := l.Path(filepath.Join(RuncRoot, strings.TrimSuffix(e.Name(), ".json"), "state.json"))
		if _, err := os.Lstat(filepath.Dir(file)); errors.Is(err, fs.ErrNotExist) {
			continue
		}
		errs = append(errs, Replace(file, data))
	}
	return errors.Join(errs...)
}

// networks is where the pods' networks have their names.
const networks = "/run/netns"

// cleanTables removes the firewall tables CRIU can leave in a pod network (CRIU issue 2828).
// It takes the networks from the list of mounts: a plain file in that folder is what is left of one.
func cleanTables(ctx context.Context, r run.Runner, l node.Layout) error {
	data, err := os.ReadFile(l.Path("/proc/self/mountinfo"))
	if err != nil {
		return err
	}
	mounts, err := node.ParseMountinfo(data)
	errs := []error{err}
	for _, m := range mounts {
		if m.Type != "nsfs" || filepath.Dir(m.Target) != networks {
			continue
		}
		enter := "--net=" + m.Target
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
