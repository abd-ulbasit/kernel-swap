package main

import (
	"slices"
	"testing"

	"github.com/abd-ulbasit/kernel-swap/internal/facts"
	"github.com/abd-ulbasit/kernel-swap/internal/save"
)

// A setting that is compared but not saved takes all pods down after the jump, on a node that has it.
// It happened: cpuset.cpus of all pods together.
func TestEveryComparedSettingIsSaved(t *testing.T) {
	notSaved := []string{
		"cgroup.freeze", // a saved container is frozen, and must run after the restore
		"cpu.idle",      // Kubernetes never sets it
	}
	for _, name := range facts.CgroupFiles {
		if slices.Contains(save.CgroupValues, name) == slices.Contains(notSaved, name) {
			t.Errorf("%s: saved or listed here as not saved, and only one of them", name)
		}
	}
}
