package save

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// A container that runs or is stopped is not paused. Resuming it would be a needless error.
func TestResumeLeavesContainersThatAreNotPaused(t *testing.T) {
	w := newWorld(t)
	w.output[" list "] = `[{"id":"s1","status":"stopped"},{"id":"c1","status":"paused"}]`
	w.paused["c1"] = true
	must(t, Resume(context.Background(), w, w.l, w.dir))
	if at := w.matching(" resume "); len(at) != 1 || len(w.paused) != 0 {
		t.Errorf("%q", w.calls)
	}
}

// noList fails to list, and fails to resume c2.
type noList struct{ *world }

func (n noList) Run(ctx context.Context, stdin []byte, name string, args ...string) ([]byte, error) {
	if slices.Contains(args, "list") || slices.Contains(args, "resume") && args[len(args)-1] == "c2" {
		return nil, boom
	}
	return n.world.Run(ctx, stdin, name, args...)
}

// A swap was killed, and since then one container ended and k3s removed it. The others must run again.
func TestResumeWithoutOneContainer(t *testing.T) {
	w := newWorld(t)
	must(t, w.save(Options{}))
	delete(w.paused, "c1")
	must(t, os.RemoveAll(filepath.Dir(w.statePath("c1"))))
	must(t, Resume(context.Background(), w, w.l, w.dir))
	if len(w.paused) != 0 {
		t.Errorf("stay frozen: %v", w.paused)
	}
}

// The container that stayed paused must be named, also when the list failed as well.
func TestResumeWithoutListNamesWhatStayedPaused(t *testing.T) {
	w := newWorld(t)
	w.paused["c2"] = true
	err := Resume(context.Background(), noList{w}, w.l, w.dir)
	if err == nil || !strings.Contains(err.Error(), "container c2") {
		t.Fatalf("%v", err)
	}
	// The others were not paused, and that is no error.
	if strings.Contains(err.Error(), "container s1") {
		t.Errorf("%v", err)
	}
}

// A state file that is not put back leaves runc with the wrong mount names.
func TestResumeReportsCopiesItCannotRead(t *testing.T) {
	for name, spoil := range map[string]func(dir string){
		"the folder": func(dir string) { put(t, filepath.Join(dir, "state"), "not a folder") },
		"one copy":   func(dir string) { must(t, os.MkdirAll(filepath.Join(dir, "state", "c1.json"), 0o700)) },
	} {
		w := newWorld(t)
		spoil(w.dir)
		err := Resume(context.Background(), w, w.l, w.dir)
		if err == nil || errors.Is(err, boom) || !strings.Contains(err.Error(), "state") {
			t.Errorf("%s: %v", name, err)
		}
	}
}
