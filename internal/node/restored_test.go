package node

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// Between the restore and the start of k3s nobody cleans up behind a program that ends.
func TestReadRestoredMarksWhatEnded(t *testing.T) {
	for name, end := range map[string]func(Layout){
		"its process is gone":            func(l Layout) { os.RemoveAll(filepath.Join(l.Root, "proc/9014")) },
		"another program has its number": func(l Layout) { write(t, l, "proc/9014/cgroup", "0::/system.slice/sshd.service\n") },
	} {
		l := tree(t)
		end(l)
		n, err := ReadRestored(l)
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		ended := 0
		for _, p := range n.Pods {
			for _, c := range p.Containers {
				if c.Ended {
					ended++
				}
			}
		}
		if c := n.Pods[1].Containers[1]; ended != 1 || !c.Ended || c.ID != pg || c.Pid != 0 || c.Cgroup != "" {
			t.Errorf("%s: %d ended, %+v", name, ended, c)
		}
		if _, err := Read(l); err == nil {
			t.Errorf("%s: Read is for a node with k3s, and says nothing", name)
		}
	}
}

// A sandbox does not end by itself, and a container without a number was never started.
func TestReadRestoredStillRefuses(t *testing.T) {
	for name, harm := range map[string]func(Layout){
		"sandbox gone":  func(l Layout) { os.RemoveAll(filepath.Join(l.Root, "proc/6307")) },
		"never started": func(l Layout) { os.Remove(filepath.Join(l.Root, tasks, pg, "init.pid")) },
	} {
		l := tree(t)
		harm(l)
		if n, err := ReadRestored(l); err == nil {
			t.Errorf("%s: %+v", name, n.Pods[1])
		}
	}
}

func TestHasRootfs(t *testing.T) {
	n := mustRead(t, tree(t))
	for _, p := range n.Pods {
		for _, c := range p.Containers {
			if !n.HasRootfs(c.ID) {
				t.Errorf("%s of %s", c.ID, p.Name)
			}
		}
	}
	if n.HasRootfs("x") || n.HasRootfs(pg[:20]) || n.HasRootfs("") {
		t.Error("a container that is not there has one")
	}
}

func TestSettings(t *testing.T) {
	l := Layout{Root: t.TempDir()}
	const huge = "/sys/kernel/mm/transparent_hugepage/enabled"
	write(t, l, "proc/sys/vm/swappiness", "60\n")
	write(t, l, huge, "always [madvise] never\n")
	for name, want := range map[string]string{"vm.swappiness": "60", huge: "madvise"} {
		if got, ok, err := ReadSetting(l, name); got != want || !ok || err != nil {
			t.Errorf("%s: %q %v %v", name, got, ok, err)
		}
		if err := WriteSetting(l, name, "[7]"); err != nil {
			t.Error(err)
		}
		if got, _, err := ReadSetting(l, name); strings.Trim(got, "[]") != "7" || err != nil {
			t.Errorf("%s was not written: %q %v", name, got, err)
		}
	}
	if _, ok, err := ReadSetting(l, "vm.none"); ok || err != nil {
		t.Errorf("a setting this kernel does not have: %v %v", ok, err)
	}
	if err := WriteSetting(l, "vm.none", "1"); err == nil {
		t.Error("written into nothing")
	}
	write(t, l, huge, "always\n")
	if _, ok, err := ReadSetting(l, huge); ok || err == nil {
		t.Errorf("no choice is marked: %v %v", ok, err)
	}
	if !strings.Contains(strings.Join(HostSettings, " "), huge) {
		t.Error("huge pages are not carried over")
	}
}

func TestAtLeast(t *testing.T) {
	for release, want := range map[string]bool{"6.2.0": true, "6.10-rc1": true, "7.0": true, "6.1.99": false, "5.14.0-503.el9": false, "x": false, "6": false} {
		if AtLeast(release, 6, 2) != want {
			t.Errorf("%s: %v", release, !want)
		}
	}
}
