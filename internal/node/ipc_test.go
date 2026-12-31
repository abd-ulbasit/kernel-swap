package node

import (
	"os"
	"path/filepath"
	"strconv"
	"testing"
)

const (
	plainMaps = "55d0-55d1 r-xp 00001000 fd:02 99 /usr/bin/x\n7ffc-7ffd rw-p 00000000 00:00 0 [stack]\n7ffe-7fff rw-p 00000000 00:00 0\n"
	sysvMap   = "7f10-7f11 rw-s 00000000 00:01 32768 /SYSV00001c84 (deleted)\n"
)

func TestHasSharedMemory(t *testing.T) {
	l := tree(t)
	c := mustRead(t, l).Pods[1].Containers[1]
	pids, err := CgroupPids(l, c.Cgroup)
	if err != nil || len(pids) < 2 {
		t.Fatal(pids, err)
	}
	for _, pid := range pids {
		write(t, l, filepath.Join("proc", strconv.Itoa(pid), "maps"), plainMaps)
	}
	if yes, err := HasSharedMemory(l, c); yes || err != nil {
		t.Errorf("no memory is shared: %v %v", yes, err)
	}
	last := filepath.Join("proc", strconv.Itoa(pids[len(pids)-1]), "maps")
	write(t, l, last, plainMaps+sysvMap)
	if yes, err := HasSharedMemory(l, c); !yes || err != nil {
		t.Errorf("a child is attached: %v %v", yes, err)
	}
	if err := os.Remove(l.Path("/" + last)); err != nil {
		t.Fatal(err)
	}
	if yes, err := HasSharedMemory(l, c); yes || err != nil {
		t.Errorf("a process that ended: %v %v", yes, err)
	}
	if err := os.Mkdir(l.Path("/"+last), 0o755); err != nil {
		t.Fatal(err)
	}
	if _, err := HasSharedMemory(l, c); err == nil {
		t.Error("it cannot be read, and that is no error")
	}
	if !attached([]byte("7f10-7f11 rw-s 00000000 00:01 32768 /SYSV00001c84")) {
		t.Error("a name without a word after it")
	}
	c.Cgroup = "gone"
	if _, err := HasSharedMemory(l, c); err == nil {
		t.Error("the group is not there, and that is no error")
	}
}

func TestPrograms(t *testing.T) {
	p := mustRead(t, tree(t)).Pods[1]
	if got := p.Programs(); len(got) != 1 || got[0].ID != pg || len(p.Containers) != 2 {
		t.Errorf("%+v of %+v", got, p.Containers)
	}
}

func FuzzAttached(f *testing.F) {
	f.Add([]byte(plainMaps))
	f.Add([]byte("a b c d e /SYSV"))
	f.Fuzz(func(t *testing.T, data []byte) {
		attached(data)
		if !attached(append(append(data, '\n'), sysvMap...)) {
			t.Error("the last line was missed")
		}
	})
}
