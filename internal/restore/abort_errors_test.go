package restore

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

// What Abort cannot remove, it must say: then the machine restarts.
func TestAbortReportsABridgeItCannotDelete(t *testing.T) {
	w := newWorld(t)
	must(t, w.restore())
	w.fail = "ip link delete cni0"
	if err := w.abort(); !errors.Is(err, boom) {
		t.Errorf("%v", err)
	}
}

// k3s must not find the containers of the old boot, and a policy that drops must not stay.
func TestAbortRemovesRuncStateAndOpensEveryChain(t *testing.T) {
	w := newWorld(t)
	must(t, w.restore())
	put(t, w.l.Path("/run/containerd/runc/k8s.io/c1/state.json"), "{}")
	must(t, w.abort())
	if exists(w.l.Path("/run/containerd/runc/k8s.io")) {
		t.Error("runc's state is left")
	}
	for _, chain := range []string{"INPUT", "FORWARD", "OUTPUT"} {
		if w.at("iptables-nft -P "+chain+" ACCEPT") < 0 {
			t.Errorf("policy of %s stays", chain)
		}
	}
}

// shell keeps the arguments of the one shell command Abort runs.
type shell struct {
	*world
	args []string
}

func (s *shell) Run(ctx context.Context, stdin []byte, name string, args ...string) ([]byte, error) {
	if name == "sh" {
		s.args = args
	}
	return s.world.Run(ctx, stdin, name, args...)
}

// pkill ends with 1 when nothing matched. Any other failure means a starter may still be there.
// The script is run for real, with a pkill that only ends with a number.
func TestOnlyNothingToKillIsNoError(t *testing.T) {
	s := &shell{world: newWorld(t)}
	must(t, Abort(t.Context(), s, s.l, s.p, s.dir))
	for code, ok := range map[string]bool{"0": true, "1": true, "2": false, "3": false} {
		dir := t.TempDir()
		must(t, os.WriteFile(filepath.Join(dir, "pkill"), []byte("#!/bin/sh\nexit "+code+"\n"), 0o755))
		cmd := exec.Command("/bin/sh", s.args...)
		cmd.Env = []string{"PATH=" + dir} // no other pkill can be found
		if err := cmd.Run(); (err == nil) != ok {
			t.Errorf("pkill ends with %s: %v", code, err)
		}
	}
}
