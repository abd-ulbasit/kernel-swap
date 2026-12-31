// Package run runs a command with a time limit and puts what went wrong into the error.
// Every other package gets it as the Runner interface, so tests need no root and no Linux.
// If it were wrong, a hung command would leave the pods paused, or a failed one would look like a success.
package run

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os/exec"
	"strings"
	"sync"
	"syscall"
	"time"
)

// Runner runs one command. stdout is returned even when the command fails.
type Runner interface {
	Run(ctx context.Context, stdin []byte, name string, args ...string) (stdout []byte, err error)
}

// Real runs commands on this machine. A zero Limit means one minute.
type Real struct{ Limit time.Duration }

// pipeWait is how long output may stay open after the command itself has ended.
const pipeWait = time.Second

func (r Real) limit() time.Duration {
	if r.Limit == 0 {
		return time.Minute
	}
	return r.Limit
}

// Run starts the command in its own process group, so the whole group can be killed.
func (r Real) Run(ctx context.Context, stdin []byte, name string, args ...string) ([]byte, error) {
	ctx, cancel := context.WithTimeout(ctx, r.limit())
	defer cancel()

	var stdout bytes.Buffer
	var last tail
	cmd := exec.CommandContext(ctx, name, args...)
	cmd.Stdin = bytes.NewReader(stdin)
	cmd.Stdout = writerFunc(func(p []byte) (int, error) {
		last.Write(p)
		return stdout.Write(p)
	})
	cmd.Stderr = &last
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	cmd.Cancel = func() error { return killGroup(cmd) }
	cmd.WaitDelay = pipeWait

	err := cmd.Run()
	if err == nil {
		return stdout.Bytes(), nil
	}
	// A child that outlived the command still holds its output. It is part of the failed command.
	if errors.Is(err, exec.ErrWaitDelay) {
		killGroup(cmd)
	}
	return stdout.Bytes(), describe(ctx, cmd, err, last.lines())
}

// killGroup signals the negative pid, which means every process in the group.
func killGroup(cmd *exec.Cmd) error {
	return syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL)
}

func describe(ctx context.Context, cmd *exec.Cmd, err error, output string) error {
	code := -1 // not started, or ended by a signal
	if cmd.ProcessState != nil {
		code = cmd.ProcessState.ExitCode()
	}
	if ctxErr := ctx.Err(); ctxErr != nil {
		err = fmt.Errorf("stopped: %w (%v)", ctxErr, err)
	}
	line := strings.Join(cmd.Args, " ")
	return fmt.Errorf("run %s: exit code %d: %w\n%s", line, code, err, output)
}

type writerFunc func([]byte) (int, error)

func (f writerFunc) Write(p []byte) (int, error) { return f(p) }

// tail keeps the end of what a command wrote. It is bounded because a command can write without end.
// stdout and stderr are copied by two goroutines, hence the lock.
type tail struct {
	mu   sync.Mutex
	data []byte
}

const (
	tailBytes = 16 << 10
	tailLines = 20
)

func (t *tail) Write(p []byte) (int, error) {
	t.mu.Lock()
	defer t.mu.Unlock()
	t.data = append(t.data, p...)
	if extra := len(t.data) - tailBytes; extra > 0 {
		t.data = t.data[extra:]
	}
	return len(p), nil
}

func (t *tail) lines() string {
	t.mu.Lock()
	defer t.mu.Unlock()
	lines := strings.Split(strings.TrimRight(string(t.data), "\n"), "\n")
	if len(lines) > tailLines {
		lines = lines[len(lines)-tailLines:]
	}
	return strings.Join(lines, "\n")
}
