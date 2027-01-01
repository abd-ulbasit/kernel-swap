package main

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/abd-ulbasit/kernel-swap/internal/patient"
)

// entry is a line on its way to the log file.
type entry struct {
	line string
	done chan struct{} // closed at the end, and then err holds what came out
	err  error
}

// Log adds "<seconds since boot> <words>" to log.txt. The log is beside the images folder, so
// that deleting images keeps it. A log that cannot be written never stops a step, and a disk that does
// not answer stops it only once and only for a moment: the pods may stand still meanwhile.
func (m *real) Log(format string, args ...any) {
	uptime, err := m.readLine("/proc/uptime")
	if err != nil {
		uptime = "?"
	}
	uptime, _, _ = strings.Cut(uptime, " ")
	words := strings.ReplaceAll(fmt.Sprintf(format, args...), "\n", " | ")
	m.write(uptime + " " + words + "\n")
	// After the file: whoever sees the line on the console finds it in the log too, if its disk answers.
	m.console(words)
}

// write sends a line on its way and waits until it is safe. The lines keep their order: each waits for the
// one before. While that one has not arrived, nobody waits for the next.
func (m *real) write(line string) {
	m.logLock.Lock()
	defer m.logLock.Unlock()
	wasLate := !m.arrived(0)
	e := &entry{line: line, done: make(chan struct{})}
	var before *entry
	if n := len(m.waiting); n > 0 {
		before = m.waiting[n-1]
	}
	go func() {
		defer close(e.done)
		if before != nil {
			<-before.done
		}
		e.err = m.appendLog(line)
	}()
	m.waiting = append(m.waiting, e)
	if wasLate {
		return
	}
	if !m.arrived(patient.Grace) {
		fmt.Fprintf(m.out, "no answer from the disk of the log for %s, and this goes on without it: %s", patient.Grace, line)
	}
}

// arrived takes the lines off the list that are in the file, and tells what went wrong with them. It says
// whether none is left.
func (m *real) arrived(limit time.Duration) bool {
	late := time.After(limit)
	for len(m.waiting) > 0 {
		e := m.waiting[0]
		select {
		case <-e.done:
		default:
			select {
			case <-e.done:
			case <-late:
				return false
			}
		}
		if e.err != nil {
			fmt.Fprintf(m.out, "cannot write the log: %v: %s", e.err, e.line)
		}
		m.waiting = m.waiting[1:]
	}
	return true
}

// lastLine is the last one that is not in the file yet, nil if all are.
func (m *real) lastLine() *entry {
	m.logLock.Lock()
	defer m.logLock.Unlock()
	if m.arrived(0) {
		return nil
	}
	return m.waiting[len(m.waiting)-1]
}

// close waits a little for the last lines: they would end with this process.
func (m *real) close() {
	m.logLock.Lock()
	defer m.logLock.Unlock()
	m.arrived(patient.Grace)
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

// syncLog is a variable so that a test can have a disk that does not answer.
var syncLog = (*os.File).Sync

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
		err = syncLog(f) // the power may be cut at any moment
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
