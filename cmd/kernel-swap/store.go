package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"time"

	"github.com/abd-ulbasit/kernel-swap/internal/save"
)

// Log adds "<seconds since boot> <words>" to log.txt. The log is beside the images folder, so
// that deleting images keeps it. A log that cannot be written never stops a step.
func (m *real) Log(format string, args ...any) {
	uptime, err := m.readLine("/proc/uptime")
	if err != nil {
		uptime = "?"
	}
	uptime, _, _ = strings.Cut(uptime, " ")
	words := strings.ReplaceAll(fmt.Sprintf(format, args...), "\n", " | ")
	line := uptime + " " + words + "\n"
	if err := m.appendLog(line); err != nil {
		fmt.Fprintf(m.out, "cannot write the log: %v: %s", err, line)
	}
	// After the file: whoever sees the line on the console finds it in the log too.
	m.console(words)
}

// kmsgLimit keeps a line below what the kernel takes in one write.
const kmsgLimit = 900

// console writes to the kernel log, at level 3 so that it reaches the serial console. Without
// /dev/kmsg it does nothing: the log file has the line.
func (m *real) console(words string) {
	f, err := os.OpenFile(m.l.Path("/dev/kmsg"), os.O_WRONLY|os.O_APPEND, 0)
	if err != nil {
		return
	}
	defer f.Close()
	f.WriteString("<3>kernel-swap: " + words[:min(len(words), kmsgLimit)] + "\n")
}

func (m *real) appendLog(line string) error {
	if err := os.MkdirAll(m.logDir, 0o700); err != nil {
		return err
	}
	f, err := os.OpenFile(filepath.Join(m.logDir, "log.txt"), os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o600)
	if err != nil {
		return err
	}
	_, err = f.WriteString(line)
	if err == nil {
		err = f.Sync() // the power may be cut at any moment
	}
	return errors.Join(err, f.Close())
}

// LogTail is the end of the log.
func (m *real) LogTail() string {
	data, err := os.ReadFile(filepath.Join(m.logDir, "log.txt"))
	if err != nil {
		return "no log: " + err.Error() + "\n"
	}
	lines := strings.SplitAfter(string(data), "\n")
	return strings.Join(lines[max(len(lines)-41, 0):], "")
}

func (m *real) Record(r result) error {
	data, err := json.Marshal(r)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(m.logDir, 0o700); err != nil {
		return err
	}
	return save.Replace(filepath.Join(m.logDir, "result.json"), data)
}

func (m *real) Last() (result, error) {
	var r result
	data, err := os.ReadFile(filepath.Join(m.logDir, "result.json"))
	if err == nil {
		err = json.Unmarshal(data, &r)
	}
	return r, err
}

var errBusy = errors.New("another kernel-swap is at work")

// lock keeps a second swap or boot out. The kernel drops it when the process ends.
func (m *real) lock() (func(), error) {
	if err := os.MkdirAll(m.logDir, 0o700); err != nil {
		return nil, err
	}
	f, err := os.OpenFile(filepath.Join(m.logDir, "lock"), os.O_CREATE|os.O_RDWR, 0o600)
	if err != nil {
		return nil, err
	}
	if err := syscall.Flock(int(f.Fd()), syscall.LOCK_EX|syscall.LOCK_NB); err != nil {
		f.Close()
		if errors.Is(err, syscall.EWOULDBLOCK) {
			return nil, errBusy
		}
		return nil, err
	}
	return func() { f.Close() }, nil
}

// lockForBoot waits for a while. After the jump nobody could restore later, and something else may just
// be running "prepare".
func (m *real) lockForBoot(ctx context.Context) (unlock func(), err error) {
	for end := time.Now().Add(m.patience); ; {
		unlock, err = m.lock()
		if !errors.Is(err, errBusy) || time.Now().After(end) {
			return unlock, err
		}
		if err := wait(ctx, 50*time.Millisecond); err != nil {
			return nil, err
		}
	}
}

const workFile = "/run/kernel-swap/work"

func (m *real) BeginWork(kind string) error {
	file := m.l.Path(workFile)
	if err := os.MkdirAll(filepath.Dir(file), 0o700); err != nil {
		return err
	}
	return os.WriteFile(file, []byte(kind), 0o600)
}

func (m *real) EndWork() error {
	err := os.Remove(m.l.Path(workFile))
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	return err
}

// Work is what was begun and did not end. A mark that cannot be read counts as the worse one.
func (m *real) Work() string {
	data, err := os.ReadFile(m.l.Path(workFile))
	switch {
	case errors.Is(err, os.ErrNotExist):
		return ""
	case string(data) != saving: // also when it cannot be read: a restart is the safe answer
		return restoring
	}
	return saving
}
