package check

import (
	"context"
	"errors"
	"os"
	"strings"
	"testing"
)

// add puts one line at the end of a mountinfo file.
func (w *world) add(t *testing.T, process, line string) {
	t.Helper()
	path := "proc/" + process + "/mountinfo"
	data, err := os.ReadFile(w.l.Path("/" + path))
	if err != nil {
		t.Fatal(err)
	}
	w.write(t, path, string(data)+line+"\n")
}

// judge gives the reasons of the postgres pod. No other pod may have one.
func (w *world) judge(t *testing.T) []string {
	t.Helper()
	noWait(t, nil)
	v := w.pods(t)
	for i, one := range v {
		if i != 1 && len(one.Reasons) != 0 {
			t.Errorf("%s: %q", one.Pod, one.Reasons)
		}
	}
	return v[1].Reasons
}

// wantReason checks for no reason at all (no words), or for one that has every word.
func wantReason(t *testing.T, got []string, words []string) {
	t.Helper()
	if words == nil {
		if len(got) != 0 {
			t.Errorf("reasons: %q", got)
		}
		return
	}
	if len(got) != 1 {
		t.Fatalf("want one reason: %q", got)
	}
	for _, word := range words {
		if !strings.Contains(got[0], word) {
			t.Errorf("%q does not say %q", got[0], word)
		}
	}
}

func askUnit(target string) string {
	return "systemctl show --property=Before,WantedBy,RequiredBy -- " + target
}

func (w *world) asked(prefix string) int {
	n := 0
	for _, c := range w.f.Calls() {
		if strings.HasPrefix(c.Line(), prefix) {
			n++
		}
	}
	return n
}

const (
	disk     = "9 1 259:1 / %s rw - ext4 /dev/sdb1 rw"
	usesDisk = "9 9 259:1 / /data rw - ext4 /dev/sdb1 rw"
)

// Only what is really there again after the jump is accepted. Everything else is refused.
func TestMountsThatWouldBeThereAgain(t *testing.T) {
	onDisk := func(target, unit string) func(*testing.T, *world) {
		return func(t *testing.T, w *world) {
			w.add(t, "self", strings.Replace(disk, "%s", target, 1))
			w.f.Answer(askUnit(target), []byte(unit), nil)
			w.add(t, "9014", usesDisk)
		}
	}
	both := func(line string) func(*testing.T, *world) {
		return func(t *testing.T, w *world) {
			w.add(t, "self", line)
			w.add(t, "9014", line)
		}
	}
	own := func(line string) func(*testing.T, *world) {
		return func(t *testing.T, w *world) { w.add(t, "9014", line) }
	}
	gone := []string{"which would not be there again", "container postgres"}
	with := func(words ...string) []string { return append(words, gone...) }
	// As systemd 262 prints them on Fedora 45.
	const (
		unit    = "RequiredBy=local-fs.target\nWantedBy=\nBefore=umount.target local-fs.target\n"
		enabled = "RequiredBy=\nWantedBy=multi-user.target\nBefore=local-fs.target umount.target\n"
		byHand  = "RequiredBy=\nWantedBy=\nBefore=umount.target local-fs.target\n"
		noauto  = "RequiredBy=var-lib-kubelet-pods-x.mount\nWantedBy=\nBefore=umount.target local-fs.target\n"
		tooLate = "RequiredBy=\nWantedBy=local-fs.target\nBefore=umount.target\n" // nofail in fstab
	)
	for _, c := range []struct {
		name  string
		plant func(*testing.T, *world)
		words []string
	}{
		{"hugetlbfs", both("9 1 0:199 / /dev/hugepages rw - hugetlbfs hugetlbfs rw"), with("a hugetlbfs at /dev/hugepages")},
		{"bpf", both("9 1 0:34 / /sys/fs/bpf rw - bpf bpf rw"), with("a bpf at /sys/fs/bpf")},
		{"debugfs", both("9 1 0:9 / /sys/kernel/debug rw - debugfs none rw"), with("a debugfs")},
		{"fusectl", own("9 9 0:40 / /sys/fs/fuse/connections rw - fusectl fusectl rw"), with("a fusectl")},
		{"a type nobody knows", own("9 9 0:500 / /x rw - newfs x rw"), with("a newfs at /x")},
		{"a ramfs of its own", own("9 9 0:501 / /r rw - ramfs ramfs rw"), with("a ramfs at /r")},
		{"an image volume", both("9 1 0:999 / /models ro - overlay overlay ro"), with("an overlay at /models")},
		{"an overlay nobody has", own("9 9 0:998 / /o ro - overlay overlay ro"), with("an overlay at /o")},
		{"a disk the kubelet mounted", onDisk("/var/lib/kubelet/pods/u/volumes/x", unit), with("an ext4 at /data")},
		{"a disk below /run", onDisk("/run/media/x", unit), with("an ext4 at /data")},
		{"a disk mounted by hand", onDisk("/mnt/data", byHand), with("an ext4 at /data")},
		{"a disk that is only mounted when a pod needs it", onDisk("/mnt/data", noauto), with("an ext4 at /data")},
		{"a disk that may come after us", onDisk("/mnt/data", tooLate), with("an ext4 at /data")},
		{"a disk with a unit that is enabled", onDisk("/mnt/data", enabled), nil},
		{"a disk the machine does not have", own(usesDisk), with("an ext4 at /data")},
		{"a disk with a unit", onDisk("/mnt/data", unit), nil},
		{"a disk with a unit at its second place", func(t *testing.T, w *world) {
			w.add(t, "self", strings.Replace(disk, "%s", "/mnt/hand", 1))
			onDisk("/mnt/data", unit)(t, w)
		}, nil},
		{"a tmpfs of its own", own("9 9 0:600 / /scratch rw - tmpfs tmpfs rw"), nil},
		{"proc", own("9 9 0:601 / /p rw - proc proc rw"), nil},
		{"sysfs", own("9 9 0:602 / /s rw - sysfs sysfs rw"), nil},
		{"cgroup2", own("9 9 0:603 / /cg rw - cgroup2 cgroup rw"), nil},
		{"mqueue", own("9 9 0:604 / /q rw - mqueue mqueue rw"), nil},
		{"devpts", own("9 9 0:605 / /pt rw - devpts devpts rw"), nil},
		{"devtmpfs", own("9 9 0:7 / /d rw - devtmpfs devtmpfs rw"), nil},
		{"the same mount twice", func(t *testing.T, w *world) {
			line := "9 9 0:500 / /x rw - newfs x rw"
			w.add(t, "9014", line)
			w.add(t, "9014", line)
		}, with("/x")},
	} {
		t.Run(c.name, func(t *testing.T) {
			w := newWorld(t)
			c.plant(t, w)
			wantReason(t, w.judge(t), c.words)
		})
	}
}

// systemd is asked only about a disk that a container uses and that "/" is not on, and only once.
func TestSystemdIsAskedLittle(t *testing.T) {
	w := newWorld(t)
	w.judge(t)
	if n := w.asked("systemctl"); n != 0 {
		t.Errorf("the real node: asked %d times", n)
	}
	w = newWorld(t)
	w.add(t, "self", strings.Replace(disk, "%s", "/mnt/data", 1))
	w.add(t, "self", "9 1 259:2 / /mnt/unused rw - ext4 /dev/sdc1 rw")
	w.f.Answer(askUnit("/mnt/data"), []byte("RequiredBy=local-fs.target\nWantedBy=\nBefore=local-fs.target\n"), nil)
	w.add(t, "9014", usesDisk)
	w.add(t, "6307", usesDisk) // the sandbox of the same pod
	wantReason(t, w.judge(t), nil)
	if n := w.asked("systemctl"); n != 1 {
		t.Errorf("asked %d times", n)
	}
}

func TestPodsFailsWhenSystemdCannotBeAsked(t *testing.T) {
	w := newWorld(t)
	w.add(t, "self", strings.Replace(disk, "%s", "/mnt/data", 1))
	w.f.Answer(askUnit("/mnt/data"), nil, errors.New("no systemd"))
	w.add(t, "9014", usesDisk)
	_, err := Pods(context.Background(), w.f, w.l, w.n)
	if err == nil || !strings.Contains(err.Error(), "/mnt/data") || !strings.Contains(err.Error(), "no systemd") {
		t.Error(err)
	}
}
