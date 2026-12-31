package save

import (
	"context"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"syscall"
	"testing"

	"github.com/abd-ulbasit/kernel-swap/internal/node"
	"github.com/abd-ulbasit/kernel-swap/internal/output"
)

// printing is a node whose programs print one more line just before they are paused.
type printing struct {
	*world
	t *testing.T
}

func (p printing) Run(ctx context.Context, stdin []byte, name string, args ...string) ([]byte, error) {
	last := args[max(len(args)-1, 0):]
	if filepath.Base(name) == "runc" && slices.Contains(args, "pause") {
		for _, c := range p.containers() {
			if c.ID == last[0] && c.Stdout != "" {
				f, err := os.OpenFile(c.Stdout, os.O_WRONLY|syscall.O_NONBLOCK, 0)
				if err != nil {
					p.t.Error(err)
					continue
				}
				f.WriteString(c.ID + " last words\n")
				f.Close()
			}
		}
	}
	if slices.Contains(args, "checkpoint") {
		for _, c := range p.containers() {
			if _, err := os.Stat(filepath.Join(p.dir, output.File(c.ID, "stdout"))); err == nil {
				p.t.Errorf("the output of %s was kept before %s was checkpointed", c.ID, last[0])
			}
		}
	}
	return p.world.Run(ctx, stdin, name, args...)
}

func (p printing) containers() []node.Container {
	var out []node.Container
	for _, x := range targets(p.n) {
		out = append(out, x.c)
	}
	return out
}

// The pipes must be read after the pause and the checkpoint. Read before, later lines are lost.
func TestLinesPrintedJustBeforeThePauseAreNotLost(t *testing.T) {
	w := newWorld(t)
	p := printing{w, t}
	must(t, Save(context.Background(), p, w.l, w.n, w.dir, Options{}))
	for _, id := range []string{"c1", "c2"} {
		got := get(t, filepath.Join(w.dir, output.File(id, "stdout")))
		if !strings.Contains(got, id+" last words") {
			t.Errorf("the last line of %s is lost, kept %q", id, got)
		}
	}
}

// Without the list of its connections, the last pod would lose them at the jump.
func TestTheLastPodHasItsConnectionsSaved(t *testing.T) {
	w := newWorld(t)
	w.n.Pods = w.n.Pods[:2] // the last pod has a network of its own
	for _, ns := range []string{"cni-a", "cni-b"} {
		w.output["--net=/run/netns/"+ns+" conntrack"] = conntrack
	}
	must(t, Save(context.Background(), w, w.l, w.n, w.dir, Options{}))
	for _, ns := range []string{"cni-a", "cni-b"} {
		if _, err := os.Stat(filepath.Join(w.dir, PodConntrackFile(ns))); err != nil {
			t.Errorf("connections of %s not saved: %v", ns, err)
		}
	}
}
