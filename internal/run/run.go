// Package run runs a command with a time limit and puts what went wrong into the error.
// Every other package gets it as the Runner interface, so tests need no root and no Linux.
// If it were wrong, a hung command would leave the pods paused, or a failed one would look like a success.
package run

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"syscall"
	"time"
)

// Runner runs one command. stdout is returned even when the command fails.
type Runner interface {
	Run(ctx context.Context, stdin []byte, name string, args ...string) (stdout []byte, err error)
}

// Real runs commands on this machine. A zero Limit means one minute. Env is added to this
// process's environment, and a PATH in it is also where command names are looked up.
type Real struct {
	Limit time.Duration
	Env   []string
}

// dying is how long a command may take to end after it was killed.
const dying = 30 * time.Second

// pipeWait is how long output may stay open after the command itself has ended.
const pipeWait = time.Second

// runIt is a variable because no test can make a process that cannot be killed.
var runIt = (*exec.Cmd).Run

type limitKey struct{}

// WithLimit gives the commands run with the new context another time limit than the usual one.
func WithLimit(ctx context.Context, limit time.Duration) context.Context {
	return context.WithValue(ctx, limitKey{}, limit)
}

// LimitIn is the limit that WithLimit gave, 0 if none.
func LimitIn(ctx context.Context) time.Duration {
	own, _ := ctx.Value(limitKey{}).(time.Duration)
	return own
}

func (r Real) limit(ctx context.Context) time.Duration {
	if own := LimitIn(ctx); own != 0 {
		return own
	}
	if r.Limit == 0 {
		return time.Minute
	}
	return r.Limit
}

// Run starts the command in its own process group, so the whole group can be killed.
func (r Real) Run(ctx context.Context, stdin []byte, name string, args ...string) ([]byte, error) {
	ctx, cancel := context.WithTimeout(ctx, r.limit(ctx))
	defer cancel()

	var stdout bytes.Buffer
	var last tail
	cmd := exec.CommandContext(ctx, name, args...)
	r.setEnv(cmd, name)
	cmd.Stdin = bytes.NewReader(stdin)
	cmd.Stdout = writerFunc(func(p []byte) (int, error) {
		last.Write(p)
		return stdout.Write(p)
	})
	cmd.Stderr = &last
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	cmd.Cancel = func() error { return killGroup(cmd) }
	cmd.WaitDelay = pipeWait

	err, ended := wait(ctx, cmd)
	if !ended {
		return nil, describe(ctx, nil, errors.New("it cannot be killed, so it waits for a disk"), strings.Join(append([]string{name}, args...), " "), last.lines())
	}
	if err == nil {
		return stdout.Bytes(), nil
	}
	// A child that outlived the command still holds its output. It is part of the failed command.
	if errors.Is(err, exec.ErrWaitDelay) {
		killGroup(cmd)
	}
	return stdout.Bytes(), describe(ctx, cmd.ProcessState, err, strings.Join(cmd.Args, " "), last.lines())
}

// wait does not wait for ever: a process that waits for a dead disk does not even end by kill -9. It is
// left behind then, and its output with it: it may still write there.
func wait(ctx context.Context, cmd *exec.Cmd) (err error, ended bool) {
	done, run := make(chan error, 1), runIt
	go func() { done <- run(cmd) }()
	select {
	case err = <-done:
		return err, true
	case <-ctx.Done(): // now it is killed
	}
	select {
	case err = <-done:
		return err, true
	case <-time.After(dying):
		return nil, false
	}
}

// setEnv is needed because exec looks a name up in our own PATH, not in the command's.
func (r Real) setEnv(cmd *exec.Cmd, name string) {
	if len(r.Env) == 0 {
		return
	}
	cmd.Env = append(os.Environ(), r.Env...) // the last value of a name wins
	path, given := "", false
	for _, entry := range r.Env {
		if value, ok := strings.CutPrefix(entry, "PATH="); ok {
			path, given = value, true
		}
	}
	if !given || strings.Contains(name, "/") {
		return
	}
	for _, dir := range filepath.SplitList(path) {
		full := filepath.Join(dir, name)
		if info, err := os.Stat(full); err == nil && info.Mode().IsRegular() && info.Mode()&0o111 != 0 {
			cmd.Path, cmd.Err = full, nil
			return
		}
	}
	cmd.Err = fmt.Errorf("%s: no such command in PATH %q", name, path)
}

// killGroup signals the negative pid, which means every process in the group.
func killGroup(cmd *exec.Cmd) error {
	return syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL)
}

func describe(ctx context.Context, state *os.ProcessState, err error, line, output string) error {
	code := -1 // not started, ended by a signal, or still there
	if state != nil {
		code = state.ExitCode()
	}
	if ctxErr := ctx.Err(); ctxErr != nil {
		err = fmt.Errorf("stopped: %w (%v)", ctxErr, err)
	}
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
