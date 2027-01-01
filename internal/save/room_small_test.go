package save

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/abd-ulbasit/kernel-swap/internal/node"
)

// A Fedora with a small disk for the firmware, and a pod that can write to /boot, as some agents can. And
// containerd keeps its layers behind a link, on a disk of its own.
func smallDisks(t *testing.T) (l node.Layout, n node.Node, dir string, free map[string]uint64) {
	root := t.TempDir()
	l, dir = node.Layout{Root: root}, filepath.Join(root, "var/lib/kernel-swap")
	put(t, filepath.Join(root, "proc/self/mountinfo"), `1 0 0:1 / / rw - btrfs /dev/vda3 rw
2 1 0:2 / /boot rw - ext4 /dev/vda2 rw
3 2 0:3 / /boot/efi rw - vfat /dev/vda1 rw
4 1 0:4 / /big rw - ext4 /dev/vdb rw
5 1 0:5 / /kubelet rw - ext4 /dev/vdc rw
6 1 0:6 / /images rw - ext4 /dev/vdd rw
`)
	put(t, filepath.Join(root, "big/layers/7/fs/file"), "")
	put(t, filepath.Join(root, "kubelet/pods/u/file"), "")
	put(t, filepath.Join(root, "images/images/c1/pages-1.img"), "")
	put(t, filepath.Join(root, "boot/efi/file"), "")
	for link, to := range map[string]string{"var/lib/layers": "../../big/layers", "var/lib/kubelet": "../../kubelet", "var/lib/kernel-swap": "../../images"} {
		must(t, os.MkdirAll(filepath.Join(root, "var/lib"), 0o755))
		must(t, os.Symlink(to, filepath.Join(root, link)))
	}
	put(t, filepath.Join(root, "a/config.json"), `{"mounts": [{"destination": "/boot", "source": "/boot", "options": ["rbind", "rw"]}]}`)
	n = node.Node{
		Overlays: []node.Mount{{Options: "rw,lowerdir=/a,upperdir=/var/lib/layers/7/fs,workdir=/w"}},
		Pods:     []node.Pod{{Containers: []node.Container{{ID: "a", Bundle: filepath.Join(root, "a")}}}},
	}
	free = map[string]uint64{"/": 300 << 20, "/boot": 90 << 20, "/boot/efi": 40 << 20, "/big": 300 << 20, "/kubelet": 300 << 20, "/images": 300 << 20}
	old := freeBytes
	t.Cleanup(func() { freeBytes = old })
	freeBytes = func(path string) (uint64, error) {
		size, ok := free["/"+strings.Trim(strings.TrimPrefix(path, root), "/")]
		if !ok {
			t.Errorf("asked about %s", path)
		}
		return size, nil
	}
	return l, n, dir, free
}

// Nothing will be written to /boot or /boot/efi, so their size is no reason.
func TestASmallDiskIsNoReason(t *testing.T) {
	l, n, dir, free := smallDisks(t)
	if err := Room(l, n, dir); err != nil {
		t.Errorf("before the jump: %v", err)
	}
	if err := RoomAtAll(l, n, dir); err != nil {
		t.Errorf("before the pods are paused: %v", err)
	}
	// A deleted file may come back to any disk that a pod writes to. Nobody knows here to which.
	put(t, filepath.Join(dir, "images/c1/ghost-file-1.img"), strings.Repeat("x", 3<<20))
	free["/boot/efi"] = 3 << 20
	if err := Room(l, n, dir); err != nil {
		t.Errorf("just enough for the deleted file: %v", err)
	}
	free["/boot/efi"]--
	if err := Room(l, n, dir); err == nil || !strings.Contains(err.Error(), "the disk of /boot/efi has 2 MB free, and the way back needs 3 MB") {
		t.Errorf("got %v", err)
	}
}

// What is known before the pods are paused is said before they are paused.
func TestRoomIsAskedForBeforeThePause(t *testing.T) {
	for _, disk := range []string{"/big", "/kubelet", "/images"} {
		l, n, dir, free := smallDisks(t)
		free[disk] = spare - 1
		for name, ask := range map[string]func(node.Layout, node.Node, string) error{"Room": Room, "RoomAtAll": RoomAtAll} {
			if err := ask(l, n, dir); err == nil || !strings.Contains(err.Error(), "the disk of "+disk+" has 255 MB free, and the way back needs 256 MB") {
				t.Errorf("%s with a full %s: %v", name, disk, err)
			}
		}
	}
}

// The first swap of a machine: there is no folder for images yet, and maybe an old one with files.
func TestRoomBeforeThereAreImages(t *testing.T) {
	l, n, dir, _ := smallDisks(t)
	put(t, filepath.Join(dir, "images/c1/ghost-file-1.img"), strings.Repeat("x", 50<<20))
	if err := RoomAtAll(l, n, dir); err != nil {
		t.Errorf("with the images of an old swap: %v", err)
	}
	must(t, os.Remove(l.Path("/var/lib/kernel-swap")))
	if err := RoomAtAll(l, n, dir); err != nil {
		t.Errorf("without a folder: %v", err)
	}
}

// A disk on which the way back writes needs the spare too, when a pod can also write there, whichever of
// them is looked at first.
func TestADiskOfBothSorts(t *testing.T) {
	l, n, dir, free := smallDisks(t)
	n.Overlays = append(n.Overlays, node.Mount{Options: "upperdir=/boot/efi/fs"})
	free["/boot"], free["/boot/efi"] = 300<<20, spare-1
	if err := RoomAtAll(l, n, dir); err == nil || !strings.Contains(err.Error(), "/boot/efi") {
		t.Errorf("got %v", err)
	}
}
