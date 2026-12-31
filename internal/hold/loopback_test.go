package hold

import (
	"errors"
	"strings"
	"testing"

	"github.com/abd-ulbasit/kernel-swap/internal/run"
)

func TestLoopback(t *testing.T) {
	f := &run.Fake{}
	for _, block := range []bool{true, false} {
		if err := Loopback(t.Context(), f, "cni-a", block); err != nil {
			t.Fatal(err)
		}
	}
	calls := f.Calls()
	if calls[0].Line() != "nsenter --net=/run/netns/cni-a nft -f -" || calls[1].Line() != calls[0].Line() {
		t.Errorf("%q %q", calls[0].Line(), calls[1].Line())
	}
	on, off := string(calls[0].Stdin), string(calls[1].Stdin)
	if !strings.Contains(on, `iifname "lo" drop`) || !strings.Contains(on, "policy accept") || strings.Contains(off, "chain") {
		t.Errorf("on:\n%s\noff:\n%s", on, off)
	}
	// Twice is fine, and so is opening what was never blocked.
	for _, in := range []string{on, off} {
		if !strings.HasPrefix(in, "add table inet kernel_swap_loopback\ndelete table inet kernel_swap_loopback\n") {
			t.Errorf("cannot run twice:\n%s", in)
		}
	}
	for _, name := range []string{"", ".", "..", "a/b"} {
		if Loopback(t.Context(), f, name, true) == nil {
			t.Errorf("%q is accepted", name)
		}
	}
	f.Answer("nsenter", nil, errors.New("no nft"))
	if err := Loopback(t.Context(), f, "cni-a", true); err == nil || !strings.Contains(err.Error(), "cni-a") {
		t.Errorf("got %v", err)
	}
}
