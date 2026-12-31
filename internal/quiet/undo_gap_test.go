package quiet

import (
	"errors"
	"os"
	"strings"
	"testing"
)

const remountBack = "mount -o remount,rw,relatime,discard=async"

// A group that cannot be woken stays frozen. Somebody must hear of it.
func TestBackTellsOfProgramsThatStayFrozen(t *testing.T) {
	w := newWorld(t)
	back, err := Make(t.Context(), w, w.root)
	if err != nil {
		t.Fatal(err)
	}
	// A folder in place of the file: writing to it fails.
	file := w.file("sys/fs/cgroup/system.slice/cgroup.freeze")
	if err := errors.Join(os.Remove(file), os.Mkdir(file, 0o755)); err != nil {
		t.Fatal(err)
	}
	if err := back(); err == nil || !strings.Contains(err.Error(), "system.slice") {
		t.Errorf("the way back said %v", err)
	}
}

// Make failed, and the way back failed too. Both must be in the error.
func TestMakeTellsWhatItCouldNotTakeBack(t *testing.T) {
	w := newWorld(t)
	w.busy = []string{"0 1"}
	w.fail = remountBack
	_, err := Make(t.Context(), w, w.root)
	if err == nil || !strings.Contains(err.Error(), "disk vda is busy") {
		t.Fatalf("got %v", err)
	}
	if !errors.Is(err, boom) {
		t.Errorf("the failed way back is not in the error: %v", err)
	}
}
