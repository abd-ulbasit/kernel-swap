package restore

import (
	"context"
	"errors"
	"path/filepath"
	"strings"
	"testing"

	"github.com/abd-ulbasit/kernel-swap/internal/node"
)

// A container started from a config that was not understood would miss mounts or namespaces.
func TestConfigsThatCannotBeRewritten(t *testing.T) {
	for name, c := range map[string]struct{ config, want string }{
		"no list of mounts": {`{"linux":{"namespaces":[]}}`, "mounts"},
		"no namespaces":     {`{"mounts":[],"linux":{}}`, "namespaces"},
	} {
		bundle := t.TempDir()
		put(t, filepath.Join(bundle, "config.json"), c.config)
		err := rewriteConfig(node.Container{Bundle: bundle}, map[int]int{})
		if err == nil || !strings.Contains(err.Error(), c.want) {
			t.Errorf("%s: %v", name, err)
		}
	}
}

// Not every step runs a command that would notice the cancel, so it is looked at between them.
func TestCancelledRestoreStartsNoMoreSteps(t *testing.T) {
	w := newWorld(t)
	ctx, cancel := context.WithCancel(t.Context())
	var steps []string
	err := Restore(ctx, w, w.l, w.p, w.dir, w, func(s string) {
		steps = append(steps, s)
		cancel()
	})
	if !errors.Is(err, context.Canceled) || len(steps) != 1 || len(w.events) != 0 {
		t.Errorf("%v, steps %q, ran %q", err, steps, w.events)
	}
}
