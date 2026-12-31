package output

import (
	"bytes"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"syscall"
	"testing"
	"time"
)

type fixture struct{ pipe, file string }

// newFixture is a pipe that a shim holds open, as after k3s was stopped.
func newFixture(t *testing.T) (fixture, *os.File) {
	t.Helper()
	dir := t.TempDir()
	f := fixture{filepath.Join(dir, "pipe"), filepath.Join(dir, "kept")}
	if err := syscall.Mkfifo(f.pipe, 0o600); err != nil {
		t.Fatal(err)
	}
	shim, err := os.OpenFile(f.pipe, os.O_RDWR, 0)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { shim.Close() })
	return f, shim
}

func waiting(t *testing.T, pipe string) string {
	t.Helper()
	fd, err := open(pipe)
	if err != nil {
		t.Fatal(err)
	}
	defer syscall.Close(fd)
	data, err := drain(fd, nil)
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

func TestKeepAndPutBack(t *testing.T) {
	for _, text := range []string{"", "line 1\nline 2\nhalf a li"} {
		f, shim := newFixture(t)
		shim.WriteString(text)
		if err := Keep(f.pipe, f.file); err != nil {
			t.Fatal(err)
		}
		if got := waiting(t, f.pipe); got != text {
			t.Errorf("a swap taken back finds %q, want %q", got, text)
		}
		kept, err := os.ReadFile(f.file)
		if err != nil || string(kept) != text {
			t.Fatalf("kept %q, %v", kept, err)
		}
		next, _ := newFixture(t)
		if err := PutBack(next.pipe, f.file); err != nil {
			t.Fatal(err)
		}
		if got := waiting(t, next.pipe); got != text {
			t.Errorf("after the swap %q, want %q", got, text)
		}
		if info, _ := os.Stat(f.file); info.Mode().Perm() != 0o600 {
			t.Errorf("others may read the log: %v", info.Mode())
		}
	}
}

// The shim waits with text in its hands when the pipe is full. All of it must come, in order.
func TestKeepWaitsForAFullPipe(t *testing.T) {
	if runtime.GOOS != "linux" {
		t.Skip("only Linux makes a pipe larger")
	}
	f, shim := newFixture(t)
	var text bytes.Buffer
	for text.Len() < 160<<10 {
		text.WriteString(strings.Repeat("x", 2500) + string(rune('a'+text.Len()%26)) + "\n")
	}
	go func() {
		for left := text.Bytes(); len(left) > 0; left = left[min(len(left), 2502):] {
			shim.Write(left[:min(len(left), 2502)])
		}
	}()
	time.Sleep(100 * time.Millisecond) // the pipe fills up
	if err := Keep(f.pipe, f.file); err != nil {
		t.Fatal(err)
	}
	kept, _ := os.ReadFile(f.file)
	if !bytes.Equal(kept, text.Bytes()) {
		t.Errorf("kept %d bytes of %d", len(kept), text.Len())
	}
	if got := waiting(t, f.pipe); got != text.String() {
		t.Errorf("left %d bytes of %d in the pipe", len(got), text.Len())
	}
	next, _ := newFixture(t)
	if err := PutBack(next.pipe, f.file); err != nil {
		t.Fatal(err)
	}
	if got := waiting(t, next.pipe); got != text.String() {
		t.Errorf("put back %d bytes of %d", len(got), text.Len())
	}
}

// Keep asks for more only when the pipe may have been full. So a full one must never hold less than
// the limit, also when each piece of text wastes most of a page.
func TestFullPipeHoldsMoreThanTheLimit(t *testing.T) {
	if runtime.GOOS != "linux" {
		t.Skip("each system packs its pipes in its own way")
	}
	for _, sizes := range [][]int{{1}, {2048}, {2049}, {3000}, {4095}, {1, 4096}, {4097}} {
		f, _ := newFixture(t)
		fd, err := open(f.pipe)
		if err != nil {
			t.Fatal(err)
		}
		total := 0
		for i := 0; ; i++ {
			n, err := syscall.Write(fd, make([]byte, sizes[i%len(sizes)]))
			if err != nil {
				break
			}
			total += n
		}
		syscall.Close(fd)
		if total < surelyNotFull {
			t.Errorf("pieces of %v: full with %d bytes", sizes, total)
		}
	}
}

func TestErrors(t *testing.T) {
	f, _ := newFixture(t)
	dir := filepath.Dir(f.pipe)
	plain := filepath.Join(dir, "plain")
	os.WriteFile(plain, nil, 0o600)
	link := filepath.Join(dir, "link")
	os.Symlink(f.pipe, link)
	for name, err := range map[string]error{
		"not a named pipe": Keep(plain, f.file), "not a named pipe ": PutBack(plain, plain),
		"link is not a named pipe": Keep(link, f.file),
		"no such file":             Keep(filepath.Join(dir, "no"), f.file), "no such file ": PutBack(f.pipe, f.file),
		"no such file  ": Keep(f.pipe, filepath.Join(dir, "no", "file")),
	} {
		if err == nil || !strings.Contains(err.Error(), strings.TrimSpace(name)) {
			t.Errorf("%s: %v", name, err)
		}
	}
	// What does not fit must be said, not dropped.
	fd, err := open(f.pipe)
	if err != nil {
		t.Fatal(err)
	}
	defer syscall.Close(fd)
	for err == nil {
		err = put(fd, make([]byte, usual/2))
	}
	if !strings.Contains(err.Error(), "do not fit") {
		t.Error(err)
	}
}
