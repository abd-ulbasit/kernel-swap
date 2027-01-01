package main

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"syscall"
	"time"

	"github.com/abd-ulbasit/kernel-swap/internal/save"
)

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
