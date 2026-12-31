package output

import (
	"os"
	"strings"
	"syscall"
	"testing"
)

// Lines that do not fit must not be dropped in silence. A full pipe works on every system.
func TestPutBackSaysWhenTheLinesDoNotFit(t *testing.T) {
	f, _ := newFixture(t)
	fd, err := open(f.pipe)
	if err != nil {
		t.Fatal(err)
	}
	defer syscall.Close(fd)
	// Big pieces first, then single bytes, until not one more fits.
	for _, size := range []int{4096, 1} {
		piece := []byte(strings.Repeat("x", size))
		for n := 0; ; n++ {
			if n > room {
				t.Fatal("the pipe never fills")
			}
			if _, err := syscall.Write(fd, piece); err == syscall.EAGAIN {
				break
			} else if err != nil {
				t.Fatal(err)
			}
		}
	}
	if err := os.WriteFile(f.file, []byte("a kept line\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := PutBack(f.pipe, f.file); err == nil || !strings.Contains(err.Error(), "do not fit") {
		t.Errorf("got %v", err)
	}
}
