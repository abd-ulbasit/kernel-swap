package main

import (
	"context"
	"slices"
	"strings"
	"testing"

	"github.com/abd-ulbasit/kernel-swap/internal/check"
	"github.com/abd-ulbasit/kernel-swap/internal/node"
)

// latePodFails is a growing node whose late pod cannot survive a swap.
type latePodFails struct{ growing }

func (l latePodFails) Verdicts(ctx context.Context, n node.Node) ([]check.Verdict, error) {
	v, err := l.growing.Verdicts(ctx, n)
	if slices.ContainsFunc(n.Pods, func(p node.Pod) bool { return p.Name == "late" }) {
		v = append(v, check.Verdict{Pod: "default/late", Reasons: []string{"it came late"}})
	}
	return v, err
}

// A pod that appeared after the first look must be judged too, or it is lost at the jump.
func TestAPodThatCameLateStopsTheSwap(t *testing.T) {
	f := latePodFails{growing{newFake(), map[string]int{}}}
	code, out := doSwapOn(t, f, false)
	if code != 1 || !strings.Contains(out, "it came late") || f.has("Save") || f.has("Jump") {
		t.Errorf("code %d, %q, %v", code, out, f.events)
	}
}

func doSwapOn(t *testing.T, m machine, dry bool) (int, string) {
	var out strings.Builder
	code := swap(t.Context(), m, "7.3", dry, &out)
	return code, out.String()
}
