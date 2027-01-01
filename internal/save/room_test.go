package save

import (
	"errors"
	"math"
	"os"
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
	root := t.TempDir()
	l, dir := node.Layout{Root: root}, filepath.Join(root, "var/lib/kernel-swap")
	// Every disk here holds something that a pod or the way back can write to, apart from those called no-.
	put(t, filepath.Join(root, "proc/self/mountinfo"), `1 0 0:1 /root / rw - btrfs /dev/vda2 rw
2 1 0:2 / /upper rw - ext4 /dev/vdb rw
3 1 0:3 / /var/lib/kubelet/pods/u/volumes/v rw - ext4 /dev/vdc rw
4 1 0:4 / /mnt/data rw - ext4 /dev/vdd rw
5 1 0:5 / /mnt/linked rw - ext4 /dev/vde rw
6 1 0:6 / /mnt/shared rw - ext4 /dev/vdf rw
7 1 0:7 / /tank rw - zfs tank/data rw
8 1 0:8 / /var/lib/kubelet rw - ext4 /dev/vdi rw
9 1 0:9 / /mnt/shared/below rw - ext4 /dev/vdj rw
10 1 0:10 / /var/lib/kernel-swap rw - ext4 /dev/vdk rw
20 1 0:20 / /no-memory rw - tmpfs tmpfs rw
21 1 0:21 / /no-writing rw - ext4 /dev/vdg rw
22 1 0:22 / /no-cd ro - iso9660 /dev/sr0 ro
23 1 0:23 / /var/lib/kubelet/pods/u/volumes/no-local rw - ext4 /dev/vdh rw
24 1 0:24 / /mnt/shared/no-cd ro - iso9660 /dev/sr1 ro
25 1 0:25 / /mnt/shared/no-memory rw - tmpfs tmpfs rw
`)
	for _, folder := range []string{"upper/7", "mnt/data/pvc-1", "mnt/data/pvc-2", "mnt/linked/x", "mnt/shared", "tank", "no-memory/shm", "no-writing", "no-cd", "srv"} {
		put(t, filepath.Join(root, folder, "file"), "")
	}
	must(t, os.Symlink("../mnt/linked", filepath.Join(root, "srv/link")))
	bundle := func(name, mounts string) node.Container {
		put(t, filepath.Join(root, name, "config.json"), `{"mounts": [`+mounts+`]}`)
		return node.Container{ID: name, Bundle: filepath.Join(root, name)}
	}
	n := node.Node{
		Overlays: []node.Mount{{Options: "rw,lowerdir=/a:/b,upperdir=" + upper + ",workdir=/w"}, {Options: "ro,lowerdir=/a"}, {Options: "upperdir=/upper/7"}},
		Pods: []node.Pod{{Containers: []node.Container{
			bundle("a", `{"destination": "/proc", "type": "proc", "source": "proc"},
				{"destination": "/dev/shm", "source": "/no-memory/shm", "options": ["rbind", "rw"]},
				{"destination": "/data", "source": "/mnt/data/pvc-1", "options": ["rbind", "rprivate", "rw"]},
				{"destination": "/v", "source": "/var/lib/kubelet/pods/u/volumes/v", "options": ["rbind", "rw"]},
				{"destination": "/local", "source": "/var/lib/kubelet/pods/u/volumes/no-local", "options": ["rbind", "ro"]},
				{"destination": "/gone", "source": "/mnt/data/gone"},
				{"destination": "/static", "source": "/no-writing", "options": ["rbind", "ro"]},
				{"destination": "/cd", "source": "/no-cd", "options": ["rbind", "rw"]},
				{"destination": "/shared", "source": "/mnt/shared", "options": ["rbind", "ro"]}`),
			bundle("b", `{"destination": "/data", "source": "/mnt/data/pvc-2"}, {"destination": "/link", "source": "/srv/link/x", "options": ["rw"]},
				{"destination": "/shared", "source": "/mnt/shared", "options": ["rw"]}, {"destination": "/tank", "source": "/tank"}`),
		}}},
	}
	put(t, filepath.Join(dir, "images/c1/ghost-file-1.img"), strings.Repeat("x", 3<<20))
	put(t, filepath.Join(dir, "images/c2/ghost-file-9.img"), strings.Repeat("x", 2<<20))
	put(t, filepath.Join(dir, "images/c2/pages-1.img"), strings.Repeat("x", 9<<20)) // this goes back into memory
	const deleted, need = 5 << 20, 256<<20 + 5<<20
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
	want := []string{dir}
	for _, path := range []string{"/var/lib/kubelet", "/", "/upper", "/mnt/data", "/var/lib/kubelet/pods/u/volumes/v", "/mnt/linked", "/mnt/shared", "/mnt/shared/below", "/tank"} {
		want = append(want, l.Path(path)) // each disk once
	}
	if !slices.Equal(asked, want) {
		t.Errorf("asked about %q", asked)
	}
	for i, path := range want {
		least, words := uint64(need), []string{"260 MB free", "261 MB"}
		if i >= 4 { // only pods write there
			least, words = deleted, []string{"4 MB free", "5 MB"}
		}
		free = map[string]uint64{path: least - 1}
		err := Room(l, n, dir)
		for _, want := range append(words, "the disk of /"+strings.TrimPrefix(strings.TrimPrefix(path, root), "/")+" has") {
			if err == nil || !strings.Contains(err.Error(), want) {
				t.Errorf("%s: %v lacks %q", path, err, want)
			}
		}
	}
	boom := errors.New("boom")
	freeBytes = func(string) (uint64, error) { return 0, boom }
	if err := Room(l, n, dir); !errors.Is(err, boom) {
		t.Error(err)
	}
	freeBytes = func(string) (uint64, error) { return need, nil }
	for _, gone := range []string{"a/config.json", "proc/self/mountinfo", "var/lib/kernel-swap/images"} {
		must(t, os.Rename(filepath.Join(root, gone), filepath.Join(root, "away")))
		if err := Room(l, n, dir); err == nil {
			t.Errorf("no error without %s", gone)
		}
		must(t, os.Rename(filepath.Join(root, "away"), filepath.Join(root, gone)))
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
