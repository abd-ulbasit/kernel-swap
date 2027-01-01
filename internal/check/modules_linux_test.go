package check

import (
	"context"
	"os/exec"
	"strings"
	"testing"

	"github.com/abd-ulbasit/kernel-swap/internal/node"
	"github.com/abd-ulbasit/kernel-swap/internal/run"
)

// The real modprobe must fail for a kernel that is not installed, or the check is worth nothing.
func TestTheRealModprobe(t *testing.T) {
	if _, err := exec.LookPath("modprobe"); err != nil {
		t.Skip("no modprobe here")
	}
	got := moduleReasons(context.Background(), run.Real{}, node.Layout{}, "6.99.0-none")
	if len(got) != 1 || !strings.Contains(got[0], "overlay") {
		t.Errorf("a kernel that is not there: %q", got)
	}
	release, err := exec.Command("uname", "-r").Output()
	if err != nil {
		t.Fatal(err)
	}
	if got := moduleReasons(context.Background(), run.Real{}, node.Layout{}, strings.TrimSpace(string(release))); len(got) != 0 {
		t.Logf("this kernel: %q", got) // a small kernel, as in a container, may lack some
	}
}
