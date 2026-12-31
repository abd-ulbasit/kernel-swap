package main

import (
	"context"
	"io"
	"strings"
	"testing"

	"github.com/abd-ulbasit/kernel-swap/internal/facts"
	"github.com/abd-ulbasit/kernel-swap/internal/node"
)

// blind is a machine whose facts can never be read.
type blind struct{ *fake }

func (b blind) Facts(ctx context.Context, n node.Node) (facts.Facts, error) {
	b.fake.Facts(ctx, n)
	return nil, boom
}

// Pods that nobody could look at are not pods that passed.
func TestBootWithoutASingleLookIsNotOk(t *testing.T) {
	f := newFake()
	f.images, f.held = true, true
	bootSteps(t.Context(), blind{f}, io.Discard)
	if !f.has("Abort") || f.has("MarkDone") || len(f.results) != 1 || !strings.HasPrefix(f.results[0].Outcome, "failed") {
		t.Errorf("%+v %v", f.results, f.events)
	}
}
