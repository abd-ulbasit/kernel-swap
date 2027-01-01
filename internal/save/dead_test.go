package save

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"github.com/abd-ulbasit/kernel-swap/internal/patient"
)

// The copies of runc's files lie on the disk of the images. If it is dead, the pods already run again when
// they are read, but their traffic opens only after that.
func TestResumeWithADeadDisk(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		w := newWorld(t)
		must(t, os.MkdirAll(filepath.Join(w.dir, "state"), 0o700))
		put(t, w.l.Path("/proc/self/mountinfo"), "20 1 0:20 / / rw - ext4 /dev/vda rw\n")
		put(t, w.l.Path("/sys/class/block/vda/stat"), "1 0 0 0 1 0 0 0 9 99 99 0 0 0 0 0 0\n")
		for _, id := range []string{"c1", "c2"} {
			put(t, filepath.Join(w.dir, "state", id+".json"), "the original")
			put(t, w.l.Path(filepath.Join(RuncRoot, id, "state.json")), "changed")
		}
		answers, reads := make(chan struct{}), 0
		defer func(old func(string) ([]byte, error)) { readState = old }(readState)
		readState = func(file string) ([]byte, error) { reads++; <-answers; return os.ReadFile(file) }
		start := time.Now()
		err := Resume(t.Context(), w, w.l, w.dir)
		if d := time.Since(start); d < 10*time.Second || d > 12*time.Second {
			t.Errorf("it took %s", d)
		}
		if !errors.Is(err, patient.ErrNoAnswer) || !strings.Contains(err.Error(), "runc") {
			t.Errorf("got %v", err)
		}
		// k3s may have changed its containers by then, so an old copy must not be put back any more.
		close(answers)
		synctest.Wait()
		if got := get(t, w.l.Path(filepath.Join(RuncRoot, "c1", "state.json"))); got != "changed" || reads != 1 {
			t.Errorf("after the disk came back %d were read, and the file holds %q", reads, got)
		}
	})
}
