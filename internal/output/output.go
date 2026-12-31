// Package output keeps what containers printed while nobody was listening.
// Between the stop of k3s and the pause of the pods the programs go on and print. Each line waits
// in a named pipe, which is memory of the old kernel. On a real machine these were 6 lines of a
// pod's log, gone without a word after the swap.
// If it were wrong, a pod's log would have a hole or lines in the wrong order, and nothing else
// about the pod would show it.
package output

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"syscall"
	"time"
)

const (
	// A pipe with less in it was not full. Linux gives it 16 pages, and starts a new page only when
	// the text does not fit in the last one, so two neighbors hold more than one page together.
	surelyNotFull = 32 << 10
	// The shim passes on what it could not write once there is room again. Programs are paused, so
	// this is at most what it had in its hands and what waits in the container's own pipe.
	quiet = 200 * time.Millisecond
	// usual is what a pipe holds. room is more than can wait in all three places together.
	usual, room = 64 << 10, 1 << 20
)

// File is the place below the images folder for what one container printed, on "stdout" or "stderr".
func File(id, name string) string { return filepath.Join("output", id+"."+name) }

// Keep copies into file what waits in the named pipe, and leaves it waiting there: the swap may be
// taken back. The container must be paused and k3s stopped, or lines would change their order.
func Keep(pipe, file string) error {
	fd, err := open(pipe)
	if err != nil {
		return err
	}
	defer syscall.Close(fd)
	data, err := drain(fd, nil)
	if err == nil && len(data) >= surelyNotFull {
		data, err = drainUntilQuiet(fd, data)
	}
	// Also after an error: what was taken out must go back.
	if err := errors.Join(err, put(fd, data)); err != nil {
		return fmt.Errorf("keep what waits in the pipe %s: %w", pipe, err)
	}
	return os.WriteFile(file, data, 0o600)
}

// PutBack writes what Keep kept into the pipe of the restored container. Somebody must hold the
// pipe open, or it is gone again when this returns.
func PutBack(pipe, file string) error {
	data, err := os.ReadFile(file)
	if err != nil {
		return err
	}
	fd, err := open(pipe)
	if err != nil {
		return err
	}
	defer syscall.Close(fd)
	if err := put(fd, data); err != nil {
		return fmt.Errorf("put %s back into the pipe %s: %w", file, pipe, err)
	}
	return nil
}

// open for reading and writing, which never waits for somebody at the other end.
func open(pipe string) (int, error) {
	info, err := os.Lstat(pipe)
	if err != nil {
		return 0, err
	}
	if info.Mode()&os.ModeNamedPipe == 0 {
		return 0, fmt.Errorf("%s is not a named pipe", pipe)
	}
	fd, err := syscall.Open(pipe, syscall.O_RDWR|syscall.O_NONBLOCK|syscall.O_CLOEXEC, 0)
	if err != nil {
		return 0, fmt.Errorf("open %s: %w", pipe, err)
	}
	return fd, nil
}

// drain adds to data what is in the pipe now.
func drain(fd int, data []byte) ([]byte, error) {
	buf := make([]byte, usual)
	for {
		n, err := syscall.Read(fd, buf)
		if err == syscall.EINTR {
			continue
		}
		if err == syscall.EAGAIN || err == nil && n == 0 {
			return data, nil
		}
		if err != nil {
			return data, err
		}
		data = append(data, buf[:n]...)
	}
}

// drainUntilQuiet ends when nothing came for a while.
func drainUntilQuiet(fd int, data []byte) ([]byte, error) {
	for {
		time.Sleep(quiet)
		more, err := drain(fd, data)
		if err != nil || len(more) == len(data) {
			return more, err
		}
		if data = more; len(data) > room {
			return data, errors.New("the container is paused and still more comes out")
		}
	}
}

// put writes all of data, after making room for it when it is more than a pipe usually holds.
func put(fd int, data []byte) error {
	if len(data) > usual {
		if err := widen(fd, room); err != nil {
			return fmt.Errorf("make the pipe larger: %w", err)
		}
	}
	for len(data) > 0 {
		n, err := syscall.Write(fd, data)
		if err == syscall.EINTR {
			continue
		}
		if err != nil {
			return fmt.Errorf("the last %d bytes do not fit: %w", len(data), err)
		}
		data = data[n:]
	}
	return nil
}
