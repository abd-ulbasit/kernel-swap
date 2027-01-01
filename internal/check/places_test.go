package check

import (
	"os"
	"strings"
	"testing"

	"github.com/abd-ulbasit/kernel-swap/internal/node"
)

// What systemd 262 prints on Fedora 45 for a line in fstab, and for a mount made by hand.
const (
	fromFstab  = "RequiredBy=local-fs.target\nWantedBy=\nBefore=umount.target local-fs.target\n"
	madeByHand = "RequiredBy=\nWantedBy=\nBefore=umount.target local-fs.target\n"
)

// mounted gives the postgres container a mount at /data that its config.json says comes from source.
func (w *world) mounted(t *testing.T, source, mountinfo string) {
	t.Helper()
	w.add(t, "9014", mountinfo)
	w.volume(t, "/data", source)
}

// bound is a mount of the machine that the kubelet made for a pod.
func (w *world) bound(t *testing.T, part, target string) {
	t.Helper()
	line := "9 1 0:36 " + part + " " + target + " rw - btrfs /dev/vda2 rw"
	w.add(t, "self", line)
	w.write(t, target[1:]+"/file", "")
	m, err := node.ParseMountinfo([]byte(line))
	if err != nil {
		t.Fatal(err)
	}
	w.n.Binds = append(w.n.Binds, m...)
}

// All disks here are one btrfs, number 0:36, as on the recorded node: "/" shows its part /root, and
// /var its part /var. So the number alone says nothing about what comes back.
func TestTheSameDiskAtAnotherPlace(t *testing.T) {
	const (
		part = " rw - btrfs /dev/vda2 rw"
		gone = "which would not be there again"
	)
	for _, c := range []struct {
		name            string
		machine         []string // mounts of the machine: part of the disk, place, what systemd says
		source, inside  string   // the folder in config.json, and the part of the disk that the pod sees
		link            string   // a link to put at source instead of a folder
		refused, asksIt bool
	}{
		{name: "a folder below /", source: "/srv/pg", inside: "/root/srv/pg"},
		{name: "a folder below /var", source: "/var/lib/pg", inside: "/var/lib/pg"},
		{name: "a subvolume mounted by hand", machine: []string{"/data", "/mnt/data", madeByHand},
			source: "/mnt/data/pg", inside: "/data/pg", refused: true},
		{name: "a subvolume from fstab", machine: []string{"/data", "/mnt/data", fromFstab},
			source: "/mnt/data/pg", inside: "/data/pg"},
		{name: "a folder that somebody bound to another place", machine: []string{"/var/big", "/mnt/data", madeByHand},
			source: "/mnt/data/pg", inside: "/var/big/pg", refused: true},
		{name: "the same folder by its own name", machine: []string{"/var/big", "/mnt/data", madeByHand},
			source: "/var/big/pg", inside: "/var/big/pg"},
		{name: "only the beginning of the name is the same", machine: []string{"/data", "/mnt/data", madeByHand},
			source: "/mnt/data2/pg", inside: "/root/mnt/data2/pg"},
		{name: "something else was mounted there since", machine: []string{"/new", "/mnt/data", fromFstab},
			source: "/mnt/data/pg", inside: "/root/mnt/data/pg", refused: true},
		{name: "through a link", machine: []string{"/data", "/mnt/data", madeByHand},
			source: "/srv/link", link: "../mnt/data/pg", inside: "/data/pg", refused: true},
		{name: "through a link to a good place", machine: []string{"/data", "/mnt/data", fromFstab},
			source: "/srv/link", link: "../mnt/data/pg", inside: "/data/pg"},
	} {
		t.Run(c.name, func(t *testing.T) {
			w := newWorld(t)
			if c.machine != nil {
				w.add(t, "self", "9 1 0:36 "+c.machine[0]+" "+c.machine[1]+part)
				w.f.Answer(askUnit(c.machine[1]), []byte(c.machine[2]), nil)
			}
			if c.link != "" {
				w.write(t, "mnt/data/pg/file", "")
				w.write(t, "srv/file", "")
				if err := os.Symlink(c.link, w.l.Path(c.source)); err != nil {
					t.Fatal(err)
				}
			}
			w.mounted(t, c.source, "9 9 0:36 "+c.inside+" /data"+part)
			words := []string{"it mounts a btrfs at /data", gone}
			if !c.refused {
				words = nil
			}
			wantReason(t, w.judge(t), words)
		})
	}
}

// Of two mounts at one place the later one is on top.
func TestTheUpperMountCounts(t *testing.T) {
	w := newWorld(t)
	w.add(t, "self", "9 1 0:36 /old /mnt/data rw - btrfs /dev/vda2 rw")
	w.add(t, "self", "9 1 0:36 /data /mnt/data rw - btrfs /dev/vda2 rw")
	w.f.Answer(askUnit("/mnt/data"), []byte(fromFstab), nil)
	w.mounted(t, "/mnt/data/pg", "9 9 0:36 /data/pg /data rw - btrfs /dev/vda2 rw")
	wantReason(t, w.judge(t), nil)
}

// What is mounted below a folder comes into the container with it, and config.json does not name it.
func TestAMountBelowAVolume(t *testing.T) {
	for unit, words := range map[string][]string{madeByHand: {"at /data/sub"}, fromFstab: nil} {
		w := newWorld(t)
		w.add(t, "self", "9 1 0:36 /var/big /srv/pg/sub rw - btrfs /dev/vda2 rw")
		w.f.Answer(askUnit("/srv/pg/sub"), []byte(unit), nil)
		w.mounted(t, "/srv/pg", "9 9 0:36 /root/srv/pg /data rw - btrfs /dev/vda2 rw")
		w.add(t, "9014", "9 9 0:36 /var/big /data/sub rw - btrfs /dev/vda2 rw")
		wantReason(t, w.judge(t), words)
	}
}

// The kubelet binds the folder of a subPath to a place of its own, and the plan makes that again from
// where it came. So the folder behind it has to come back.
func TestABindOfTheKubelet(t *testing.T) {
	const place = "/var/lib/kubelet/pods/8e0cde0e-7c5b-4b61-8a5c-c1fc8c9dbb8e/volume-subpaths/v/postgres/0"
	for unit, words := range map[string][]string{madeByHand: {"it mounts a btrfs at /data"}, fromFstab: nil} {
		w := newWorld(t)
		w.add(t, "self", "9 1 0:36 /data /mnt/data rw - btrfs /dev/vda2 rw")
		w.f.Answer(askUnit("/mnt/data"), []byte(unit), nil)
		w.bound(t, "/data/pg", place)
		w.mounted(t, place, "9 9 0:36 /data/pg /data rw - btrfs /dev/vda2 rw")
		wantReason(t, w.judge(t), words)
	}
}

// Without a word in config.json nobody can say which of two places it is. Then both must come back.
func TestAMountThatConfigDoesNotName(t *testing.T) {
	for _, c := range []struct {
		first, second string
		words         []string
	}{{fromFstab, fromFstab, nil}, {fromFstab, madeByHand, []string{"/data"}}, {madeByHand, fromFstab, []string{"/data"}}} {
		w := newWorld(t)
		for place, unit := range map[string]string{"/mnt/a": c.first, "/mnt/b": c.second} {
			w.add(t, "self", strings.Replace(disk, "%s", place, 1))
			w.f.Answer(askUnit(place), []byte(unit), nil)
		}
		w.add(t, "9014", usesDisk)
		wantReason(t, w.judge(t), c.words)
	}
}

// A container's group can hold groups of its own. If the first process is in one of these, only that
// one would sleep while the others are still on their way back.
func TestAFirstProcessInAGroupBelow(t *testing.T) {
	w := newWorld(t)
	c := &w.n.Pods[1].Containers[1]
	w.write(t, "sys/fs/cgroup/"+c.Cgroup+"/init/cgroup.procs", "9014\n")
	w.write(t, "sys/fs/cgroup/"+c.Cgroup+"/init/cgroup.events", "populated 1\nfrozen 0\n")
	c.Cgroup += "/init"
	wantReason(t, w.judge(t), []string{"container postgres: its first process is in a control group of its own, init"})
}
