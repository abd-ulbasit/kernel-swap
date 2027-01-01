package save

import (
	"errors"
	"math"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/abd-ulbasit/kernel-swap/internal/node"
)

// On 2027-01-01 a disk was full when the save had just ended. CRIU found no room for a deleted file after
// the jump, and all pods started anew.
func TestRoomForTheWayBack(t *testing.T) {
	const upper = "/var/lib/rancher/k3s/agent/containerd/snapshots/7/fs"
	n := node.Node{
		Overlays: []node.Mount{{Options: "rw,lowerdir=/a:/b,upperdir=" + upper + ",workdir=/w"}, {Options: "ro,lowerdir=/a"}},
		Binds:    []node.Mount{{Source: "/dev/vdb", Target: "/var/lib/kubelet/pods/u/volumes/v"}, {Source: "tmpfs", Target: "/memory"}},
	}
	l, dir := node.Layout{Root: "/host"}, t.TempDir()
	put(t, filepath.Join(dir, "images/c1/ghost-file-1.img"), strings.Repeat("x", 3<<20))
	put(t, filepath.Join(dir, "images/c2/ghost-file-9.img"), strings.Repeat("x", 2<<20))
	put(t, filepath.Join(dir, "images/c2/pages-1.img"), strings.Repeat("x", 9<<20)) // this goes back into memory
	const need = 256<<20 + 5<<20
	var asked []string
	free := map[string]uint64{}
	old := freeBytes
	t.Cleanup(func() { freeBytes = old })
	freeBytes = func(path string) (uint64, error) {
		asked = append(asked, path)
		if size, ok := free[path]; ok {
			return size, nil
		}
		return need, nil
	}
	if err := Room(l, n, dir); err != nil {
		t.Errorf("just enough: %v", err)
	}
	want := []string{dir, "/host/var/lib/kubelet/pods", "/host" + upper, "/host/var/lib/kubelet/pods/u/volumes/v"}
	if !slices.Equal(asked, want) {
		t.Errorf("asked about %q", asked)
	}
	for _, path := range want {
		free = map[string]uint64{path: need - 1}
		if err := Room(l, n, dir); err == nil || !strings.Contains(err.Error(), path) || !strings.Contains(err.Error(), "260 MB free") || !strings.Contains(err.Error(), "261 MB") {
			t.Errorf("%s: %v", path, err)
		}
	}
	boom := errors.New("boom")
	freeBytes = func(string) (uint64, error) { return 0, boom }
	if err := Room(l, n, dir); !errors.Is(err, boom) {
		t.Error(err)
	}
	if err := Room(l, n, filepath.Join(dir, "gone")); err == nil {
		t.Error("no error without the images")
	}
}

func TestFreeBytesOfARealDisk(t *testing.T) {
	dir := t.TempDir()
	said, err := exec.Command("df", "-kP", dir).Output()
	must(t, err)
	kilobytes, err := strconv.ParseFloat(strings.Fields(strings.Split(string(said), "\n")[1])[3], 64)
	must(t, err)
	// Other programs write meanwhile.
	if got, err := freeBytes(dir); err != nil || math.Abs(float64(got)/1024-kilobytes) > kilobytes/10 {
		t.Errorf("%d bytes, %v, but df says %.0f kB", got, err, kilobytes)
	}
	if _, err := freeBytes(filepath.Join(dir, "gone")); err == nil {
		t.Error("no error for a folder that is not there")
	}
}
