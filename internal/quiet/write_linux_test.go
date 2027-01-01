package quiet

import (
	"os"
	"testing"

	"github.com/abd-ulbasit/kernel-swap/internal/node"
)

// The real kernel, not ours: what it says about an open folder must fit its own list of mounts.
func TestDeviceAtOnARealKernel(t *testing.T) {
	data, err := os.ReadFile("/proc/self/mountinfo")
	if err != nil {
		t.Fatal(err)
	}
	mounts, err := node.ParseMountinfo(data)
	if err != nil {
		t.Fatal(err)
	}
	for _, folder := range []string{"/", "/proc"} {
		want := ""
		for _, m := range mounts {
			if m.Target == folder {
				want = m.Device // the last one is on top
			}
		}
		if got, err := deviceAt("/", folder); err != nil || want == "" || got != want {
			t.Errorf("%s: %q %v, want %q", folder, got, err, want)
		}
	}
}
