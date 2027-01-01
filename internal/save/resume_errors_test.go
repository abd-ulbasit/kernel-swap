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

// oneStopped has one more container, which is stopped.
type oneStopped struct{ *world }

func (o oneStopped) Run(ctx context.Context, stdin []byte, name string, args ...string) ([]byte, error) {
	out, err := o.world.Run(ctx, stdin, name, args...)
	if slices.Contains(args, "list") && slices.Contains(args, "json") {
		out = append([]byte(`[{"id":"s1","status":"stopped"},`), out[1:]...)
	}
	return out, err
}

// A container that runs or is stopped is not paused. Resuming it would be a needless error.
func TestResumeLeavesContainersThatAreNotPaused(t *testing.T) {
	w := newWorld(t)
	w.paused["c1"] = true
	must(t, Resume(context.Background(), oneStopped{w}, w.l, w.dir))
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

// What is left of a pod's network is a plain file. It is no network, and must not keep a taken back swap from ending.
func TestResumeLooksOnlyIntoNetworks(t *testing.T) {
	w := newWorld(t)
	put(t, w.l.Path("/run/netns/cni-old"), "")
	info := w.l.Path("/proc/self/mountinfo")
	put(t, info, get(t, info)+"7 1 0:60 / /run/netns/memory rw - tmpfs tmpfs rw\n8 1 0:5 net:[1] /run/docker/netns/x rw - nsfs nsfs rw\n")
	must(t, Resume(context.Background(), w, w.l, w.dir))
	var looked []string
	for _, line := range w.calls {
		if name, ok := strings.CutSuffix(line, " nft list tables"); ok {
			looked = append(looked, name)
		}
	}
	if !slices.Equal(looked, []string{"nsenter --net=/run/netns/cni-a", "nsenter --net=/run/netns/cni-b"}) {
		t.Errorf("looked into %q", looked)
	}
	w.fail = "cni-b nft list tables"
	if err := Resume(context.Background(), w, w.l, w.dir); !errors.Is(err, boom) {
		t.Errorf("a network that cannot be read: %v", err)
	}
	must(t, os.Remove(w.l.Path("/proc/self/mountinfo")))
	if err := Resume(context.Background(), w, w.l, w.dir); err == nil || !strings.Contains(err.Error(), "mountinfo") {
		t.Errorf("without the list of mounts: %v", err)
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
