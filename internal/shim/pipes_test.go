package shim

import (
	"encoding/json"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"syscall"
	"testing"
	"time"

	"google.golang.org/protobuf/encoding/protowire"
)

// hasReader: a writer that does not wait can only open a pipe that somebody reads.
func hasReader(pipe string) bool {
	w, err := os.OpenFile(pipe, os.O_WRONLY|syscall.O_NONBLOCK, 0)
	if err == nil {
		w.Close()
	}
	return err == nil
}

// leaveBehind starts a process that keeps the shim's output open, as a real shim does.
func leaveBehind(dir string) {
	cmd := exec.Command(os.Args[0])
	cmd.Env = append(os.Environ(), "LEFT_BEHIND="+dir)
	cmd.Stdout = os.Stdout
	cmd.Start()
}

// stayUntilGone ends when the test removes its folder, so nothing is left after it.
func stayUntilGone(dir string) {
	for range 600 {
		if _, err := os.Stat(dir); err != nil {
			return
		}
		time.Sleep(50 * time.Millisecond)
	}
}

// What the shim writes before anybody holds the pipe would be lost, or would stop it.
func TestPipesAreHeldBeforeTheShimRuns(t *testing.T) {
	f := newFixture(t)
	if _, err := f.start(""); err != nil {
		t.Fatal(err)
	}
	var record struct{ Reader bool }
	data, _ := os.ReadFile(filepath.Join(f.dir, "record"))
	if json.Unmarshal(data, &record); !record.Reader {
		t.Errorf("the shim found no reader: %s", data)
	}
}

// k3s must not see the end of a log only because the container has not opened the pipe yet. So
// the holder is a writer too: a reader then finds "nothing yet", not "the end".
func TestHeldPipeDoesNotEnd(t *testing.T) {
	f := newFixture(t)
	if _, err := f.start(""); err != nil {
		t.Fatal(err)
	}
	fd, err := syscall.Open(f.stdout, syscall.O_RDONLY|syscall.O_NONBLOCK, 0)
	if err != nil {
		t.Fatal(err)
	}
	defer syscall.Close(fd)
	if n, err := syscall.Read(fd, make([]byte, 1)); !errors.Is(err, syscall.EAGAIN) {
		t.Errorf("read %d bytes, %v", n, err)
	}
}

// The real shim stays and keeps the output open. Its answer is complete, and Start must neither
// fail nor wait for it to end. This takes as long as Start waits for the output, one second.
func TestStartDoesNotWaitForTheShimThatStays(t *testing.T) {
	f := newFixture(t)
	f.put(t, "leave", "")
	done := make(chan error, 1)
	go func() {
		_, err := f.start("/img")
		done <- err
	}()
	select {
	case err := <-done:
		if err != nil {
			t.Error(err)
		}
	case <-time.After(10 * time.Second):
		t.Error("still waiting for the output")
		os.RemoveAll(f.dir) // ends the process that holds it
		<-done
	}
}

func TestStartHasATimeLimitByDefault(t *testing.T) {
	f := newFixture(t)
	if _, err := f.start(""); err != nil {
		t.Fatal(err)
	}
	if f.s.left <= 0 || f.s.left > time.Minute {
		t.Errorf("%v left to create the task, want at most a minute", f.s.left)
	}
}

func TestCloseTwice(t *testing.T) {
	f := newFixture(t)
	if _, err := f.start(""); err != nil {
		t.Fatal(err)
	}
	for range 2 {
		if err := f.c.Close(); err != nil {
			t.Error(err)
		}
	}
}

// A field of the message that only looks like an address must not be dialled or written down.
func TestAddressInProtobufMustBePlain(t *testing.T) {
	for _, address := range []string{"unix://relative/path", "unix:///with space", "unix:///line\nbreak"} {
		data := protowire.AppendString(protowire.AppendTag(nil, 2, protowire.BytesType), address)
		if got, err := parseAddress(data); err == nil {
			t.Errorf("%q: got %q", address, got)
		}
	}
}
