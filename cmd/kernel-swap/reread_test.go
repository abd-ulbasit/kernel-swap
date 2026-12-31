package main

import (
	"context"
	"io"
	"slices"
	"testing"

	"github.com/abd-ulbasit/kernel-swap/internal/facts"
	"github.com/abd-ulbasit/kernel-swap/internal/node"
)

// growing is a node that gets a pod between the first look and the second one.
type growing struct {
	*fake
	used map[string]int // step -> how many pods it was given
}

func (g growing) ReadNode() (node.Node, error) {
	n, err := g.fake.ReadNode()
	if g.count["ReadNode"] > 1 {
		n.Pods = append(slices.Clone(n.Pods), node.Pod{Namespace: "default", Name: "late"})
	}
	return n, err
}

func (g growing) Facts(ctx context.Context, n node.Node) (facts.Facts, error) {
	g.used["Facts"] = len(n.Pods)
	return g.fake.Facts(ctx, n)
}

func (g growing) Save(ctx context.Context, n node.Node) error {
	g.used["Save"] = len(n.Pods)
	return g.fake.Save(ctx, n)
}

func (g growing) Resume(ctx context.Context, n node.Node) error {
	g.used["Resume"] = len(n.Pods)
	return g.fake.Resume(ctx, n)
}

// Only the look after k3s stopped is true. A pod that the plan or the way back does not know
// would be lost at the jump, or stay frozen.
func TestWhatIsReadAfterK3sStoppedCounts(t *testing.T) {
	g := growing{newFake(), map[string]int{}}
	g.fail = "Jump"
	swap(t.Context(), g, "7.3", false, io.Discard)
	for _, step := range []string{"Facts", "Save", "Resume"} {
		if g.used[step] != 2 {
			t.Errorf("%s got %d pods, want 2", step, g.used[step])
		}
	}
	if g.sealed == nil || len(g.sealed.Node.Pods) != 2 {
		t.Errorf("plan: %+v", g.sealed)
	}
}
