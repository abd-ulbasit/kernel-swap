package main

import (
	"context"
	"errors"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/abd-ulbasit/kernel-swap/internal/run"
)

// disk looks at the machine at the moment when the file systems are told to write all they have.
type disk struct {
	run.Runner
	m      *real
	files  []installed
	before []string // the commands so far
	synced []string // the folders whose file systems were written
	late   []string // what was not in place yet at that moment
	limit  time.Duration
}

func (d *disk) Run(ctx context.Context, stdin []byte, name string, args ...string) ([]byte, error) {
	if name == "sync" {
		if len(args) < 2 || args[0] != "-f" {
			return nil, errors.New("a sync without -f never says that it failed")
		}
		d.synced = append(d.synced, args[1:]...)
		d.limit = run.LimitIn(ctx)
		for _, f := range d.files {
			if get(d.m.l.Path(f.path)) != string(f.data) {
				d.late = append(d.late, f.path)
			}
		}
		if !slices.ContainsFunc(d.before, func(line string) bool { return strings.HasPrefix(line, "systemctl enable") }) {
			d.late = append(d.late, "the links of systemctl enable")
		}
	}
	d.before = append(d.before, name+" "+strings.Join(args, " "))
	return d.Runner.Run(ctx, stdin, name, args...)
}

// uncovered are the folders of installed files that no synced folder holds. Each of /etc, /usr/local and
// what is below them may be a file system of its own, so a folder further up is not enough.
func (d *disk) uncovered() []string {
	var out []string
	for _, f := range append(d.files, installed{path: unitDir + "/x"}) {
		if folder := filepath.Dir(d.m.l.Path(f.path)); !slices.Contains(d.synced, folder) {
			out = append(out, folder)
		}
	}
	return out
}

func watched(t *testing.T, binary string) (*disk, *run.Fake) {
	m, f := newReal(t)
	files, err := toInstall(binary)
	must(t, err)
	d := &disk{Runner: f, m: m, files: files}
	m.r = d
	return d, f
}

// The power may go the moment after prepare ended. In the lab it took both units away.
func TestPrepareEndsOnlyWhenAllIsOnTheDisk(t *testing.T) {
	binary := someProgram(t, "version 1")
	d, _ := watched(t, binary)
	must(t, d.m.prepare(t.Context(), binary))
	if len(d.synced) == 0 || len(d.late) != 0 || len(d.uncovered()) != 0 {
		t.Errorf("synced %q, not there yet: %q, not synced: %q", d.synced, d.late, d.uncovered())
	}
	if last := d.before[len(d.before)-1]; !strings.HasPrefix(last, "sync -f ") {
		t.Errorf("something came after the sync: %q", last)
	}
}

// The first prepare may have been stopped between the files and the sync. The second finds all in
// place, and then it must not end before that is safe.
func TestPrepareAgainAlsoSyncs(t *testing.T) {
	binary := someProgram(t, "version 1")
	d, _ := watched(t, binary)
	must(t, d.m.prepare(t.Context(), binary))
	d.synced = nil
	count := len(d.before)
	must(t, d.m.prepare(t.Context(), binary))
	if len(d.synced) == 0 || len(d.uncovered()) != 0 {
		t.Errorf("synced %q, not synced: %q", d.synced, d.uncovered())
	}
	if slices.Contains(d.before[count:], "systemctl daemon-reload") {
		t.Error("a reload for nothing can put the CPU weight of a pod back to 100")
	}
}

func TestPrepareFailsWhenTheDiskDoes(t *testing.T) {
	for _, again := range []bool{false, true} {
		m, f := newReal(t)
		binary := someProgram(t, "version 1")
		if again {
			must(t, m.prepare(t.Context(), binary))
		}
		f.Answer("sync", nil, boom)
		if err := m.prepare(t.Context(), binary); !errors.Is(err, boom) {
			t.Errorf("again %v: the disk did not take it, and prepare says %v", again, err)
		}
	}
}

// The runner ends a command after a minute. Under load a swap waited 59 s for the disk, so a minute is
// not enough here, and a prepare that gives up too early would be a fault of its own.
func TestPrepareGivesABusyDiskTime(t *testing.T) {
	binary := someProgram(t, "version 1")
	d, _ := watched(t, binary)
	must(t, d.m.prepare(t.Context(), binary))
	if d.limit < 5*time.Minute {
		t.Errorf("the sync may take %s", d.limit)
	}
}
