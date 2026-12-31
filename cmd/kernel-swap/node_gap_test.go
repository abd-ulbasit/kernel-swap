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

// resumes notes how many pods each resume was given.
type resumes struct {
	growing
	got *[]int
}

func (r resumes) Resume(ctx context.Context, n node.Node) error {
	*r.got = append(*r.got, len(n.Pods))
	return r.growing.Resume(ctx, n)
}

// A dry run resumes the pods that were saved. A pod left out would stay frozen.
func TestDryRunResumesEveryPodItSaved(t *testing.T) {
	f := resumes{growing{newFake(), map[string]int{}}, new([]int)}
	code, out := doSwapOn(t, f, true)
	if code != 0 {
		t.Fatalf("code %d, %q", code, out)
	}
	// The first resume is the one of the dry run itself, the next is the way back.
	if len(*f.got) == 0 || (*f.got)[0] != 2 {
		t.Errorf("resume got %v pods, want 2 from the start", *f.got)
	}
}

func doSwapOn(t *testing.T, m machine, dry bool) (int, string) {
	var out strings.Builder
	code := swap(t.Context(), m, "7.3", dry, &out)
	return code, out.String()
}
