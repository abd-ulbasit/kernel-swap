package patient

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/abd-ulbasit/kernel-swap/internal/node"
)

func put(t *testing.T, file, text string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(file), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(file, []byte(text), 0o644); err != nil {
		t.Fatal(err)
	}
}

// numbers is a line of /sys/class/block/<disk>/stat. The ninth and tenth also move while a dead disk
// holds requests: how many are under way, and for how long there have been any.
func numbers(n ...int) string {
	f := make([]string, 17)
	for i := range f {
		f[i] = "0"
	}
	for i := 0; i < len(n); i += 2 {
		f[n[i]-1] = fmt.Sprint(n[i+1])
	}
	return "  " + strings.Join(f, "  ") + "\n"
}

func machine(t *testing.T, mounts string) node.Layout {
	l := node.Layout{Root: t.TempDir()}
	put(t, l.Path("/proc/self/mountinfo"), mounts)
	return l
}

func TestTheDiskCountsWhatItAnswered(t *testing.T) {
	l := machine(t, "20 1 0:20 / / rw - ext4 /dev/vda2 rw\n21 20 0:21 / /var/lib/kernel-swap rw - ext4 /dev/vdb rw\n")
	put(t, l.Path("/sys/class/block/vda2/stat"), numbers(1, 50))
	file := l.Path("/sys/class/block/vdb/stat")
	put(t, file, numbers(1, 3, 5, 4))
	moved, err := Disk(l, "/var/lib/kernel-swap")
	if err != nil {
		t.Fatal(err)
	}
	before := moved()
	put(t, file, numbers(1, 3, 5, 4, 9, 12, 10, 90000, 11, 70000))
	if moved() != before {
		t.Error("a disk that only holds requests was taken for one that answers them")
	}
	put(t, l.Path("/sys/class/block/vda2/stat"), numbers(1, 99))
	if moved() != before {
		t.Error("another disk answered")
	}
	for _, field := range []int{1, 5, 12, 16} { // reads, writes, discards, flushes
		put(t, file, numbers(1, 3, 5, 4, field, 40))
		if moved() == before {
			t.Errorf("field %d moved, and nobody saw it", field)
		}
	}
	// A disk that is pulled out answers nothing more.
	if err := os.Remove(file); err != nil {
		t.Fatal(err)
	}
	if gone := moved(); gone != moved() {
		t.Error("a disk that is gone moves")
	}
}

// btrfs names one of its disks in the list of mounts, and may write to another one.
func TestAllDisksOfABtrfsCount(t *testing.T) {
	l := machine(t, "20 1 0:20 / / rw - btrfs /dev/vda2 rw\n")
	for _, name := range []string{"vda2", "vdc"} {
		put(t, l.Path("/sys/class/block/"+name+"/stat"), numbers(5, 1))
		put(t, l.Path("/sys/fs/btrfs/0f-1/devices/"+name+"/stat"), "")
	}
	put(t, l.Path("/sys/fs/btrfs/0f-2/devices/vdd/stat"), "")
	put(t, l.Path("/sys/class/block/vdd/stat"), numbers(5, 1))
	moved, err := Disk(l, "/var/lib/kernel-swap")
	if err != nil {
		t.Fatal(err)
	}
	before := moved()
	put(t, l.Path("/sys/class/block/vdd/stat"), numbers(5, 2))
	if moved() != before {
		t.Error("that disk belongs to another file system")
	}
	put(t, l.Path("/sys/class/block/vdc/stat"), numbers(5, 2))
	if moved() == before {
		t.Error("the second disk of the file system answered, and nobody saw it")
	}
}

// LVM: /dev/mapper/<name> is a link to /dev/dm-0.
func TestADiskBehindALink(t *testing.T) {
	l := machine(t, "20 1 0:20 / / rw - xfs /dev/mapper/root rw\n")
	put(t, l.Path("/dev/dm-0"), "")
	put(t, l.Path("/sys/class/block/dm-0/stat"), numbers(5, 1))
	if err := os.MkdirAll(l.Path("/dev/mapper"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink("../dm-0", l.Path("/dev/mapper/root")); err != nil {
		t.Fatal(err)
	}
	if _, err := Disk(l, "/var/lib/kernel-swap"); err != nil {
		t.Error(err)
	}
}

func TestNoCount(t *testing.T) {
	for name, mounts := range map[string]string{
		"a pool":         "20 1 0:20 / / rw - zfs tank/root rw\n",
		"no such disk":   "20 1 0:20 / / rw - ext4 /dev/vdx rw\n",
		"no mount":       "",
		"no list at all": "nonsense\n",
	} {
		if _, err := Disk(machine(t, mounts), "/var/lib/kernel-swap"); err == nil {
			t.Errorf("%s: no error", name)
		}
	}
	l := machine(t, "20 1 0:20 / / rw - nfs4 nas:/vda rw\n")
	put(t, l.Path("/sys/class/block/vda/stat"), numbers(5, 1))
	if _, err := Disk(l, "/var/lib/kernel-swap"); err == nil {
		t.Error("a share of another machine was taken for the disk of the same name")
	}
	l = machine(t, "20 1 0:20 / / rw - ext4 /dev/vda rw\n")
	put(t, l.Path("/sys/class/block/vda/stat"), "1 2 3\n")
	if _, err := Disk(l, "/var/lib/kernel-swap"); err == nil {
		t.Error("three numbers are not a count")
	}
}

// With the counting switched off the numbers stand still, and a living disk would be taken for a dead one.
func TestACountThatIsSwitchedOff(t *testing.T) {
	for name, file := range map[string]string{"a whole disk": "/sys/devices/vda/queue/iostats", "a partition": "/sys/devices/vda/vda2/../queue/iostats"} {
		part := "vda"
		if name == "a partition" {
			part = "vda/vda2"
		}
		l := machine(t, "20 1 0:20 / / rw - ext4 /dev/"+filepath.Base(part)+" rw\n")
		put(t, l.Path("/sys/devices/"+part+"/stat"), numbers(5, 1))
		put(t, l.Path("/sys/class/block/x"), "")
		if err := os.Symlink("../../devices/"+part, l.Path("/sys/class/block/"+filepath.Base(part))); err != nil {
			t.Fatal(err)
		}
		for on, good := range map[string]bool{"1\n": true, "0\n": false} {
			put(t, l.Path(file), on)
			if _, err := Disk(l, "/"); (err == nil) != good {
				t.Errorf("%s with iostats %q: %v", name, on, err)
			}
			if _, err := AllDisks(l); (err == nil) != good {
				t.Errorf("all disks, %s with iostats %q: %v", name, on, err)
			}
		}
	}
}

// One of the disks of a btrfs does not count. If only that one answers, the sum stands still.
func TestOneDiskOfABtrfsDoesNotCount(t *testing.T) {
	l := machine(t, "20 1 0:20 / / rw - btrfs /dev/vda2 rw\n")
	for _, name := range []string{"vda2", "vdc"} {
		put(t, l.Path("/sys/class/block/"+name+"/stat"), numbers(5, 1))
		put(t, l.Path("/sys/fs/btrfs/0f-1/devices/"+name+"/stat"), "")
	}
	put(t, l.Path("/sys/class/block/vdc/queue/iostats"), "0\n")
	if _, err := Disk(l, "/"); err == nil {
		t.Error("no error")
	}
}

func TestAllDisksTogether(t *testing.T) {
	l := machine(t, "")
	if _, err := AllDisks(l); err == nil {
		t.Error("no disk at all, and no error")
	}
	for _, name := range []string{"vda", "vdb"} {
		put(t, l.Path("/sys/class/block/"+name+"/stat"), numbers(5, 1))
	}
	put(t, l.Path("/sys/class/block/odd/stat"), "1 2 3\n") // one that does not count is no reason to count none
	moved, err := AllDisks(l)
	if err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"vda", "vdb"} {
		before := moved()
		put(t, l.Path("/sys/class/block/"+name+"/stat"), numbers(5, 9))
		if moved() == before {
			t.Errorf("%s answered, and nobody saw it", name)
		}
	}
}
