package run

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"
)

// gone waits a short while for a process to disappear. The kernel reaps a killed orphan a moment later.
func gone(pid int) bool {
	for range 100 {
		if errors.Is(syscall.Kill(pid, 0), syscall.ESRCH) {
			return true
		}
		time.Sleep(10 * time.Millisecond)
	}
	return false
}

func childPid(t *testing.T, out []byte) int {
	t.Helper()
	pid, err := strconv.Atoi(strings.TrimSpace(string(out)))
	if err != nil {
		t.Fatalf("stdout %q holds no pid: %v", out, err)
	}
	return pid
}

func TestTimeLimitKillsChildren(t *testing.T) {
	start := time.Now()
	// Long enough for the shell to start and say the number, also on a busy computer: 0.3 s was not.
	out, err := Real{Limit: 3 * time.Second}.Run(context.Background(), nil, "sh", "-c", "sleep 30 & echo $!; wait")
	if err == nil || !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("want a deadline error, got %v", err)
	}
	if d := time.Since(start); d > 20*time.Second {
		t.Fatalf("took %v", d)
	}
	if pid := childPid(t, out); !gone(pid) {
		syscall.Kill(pid, syscall.SIGKILL)
		t.Fatalf("child %d is still alive", pid)
	}
}

// A command that ends but leaves a child holding its output must not hang, and is not a success.
func TestLeftBehindChildIsAnErrorAndDies(t *testing.T) {
	out, err := Real{Limit: 20 * time.Second}.Run(context.Background(), nil, "sh", "-c", "sleep 30 & echo $!")
	if err == nil {
		t.Fatal("want an error")
	}
	if pid := childPid(t, out); !gone(pid) {
		syscall.Kill(pid, syscall.SIGKILL)
		t.Fatalf("child %d is still alive", pid)
	}
}

func TestErrorHoldsCommandCodeAndLastLines(t *testing.T) {
	out, err := Real{}.Run(context.Background(), nil, "sh", "-c", "for i in $(seq 101 130); do echo line$i; done; echo oops >&2; exit 7")
	if err == nil {
		t.Fatal("want an error")
	}
	msg := err.Error()
	for _, want := range []string{"sh -c", "exit code 7", "line130", "line112", "oops"} {
		if !strings.Contains(msg, want) {
			t.Errorf("error does not hold %q:\n%s", want, msg)
		}
	}
	// The command itself is in the message, so look for whole lines.
	for _, not := range []string{"\nline101\n", "\nline110\n"} {
		if strings.Contains(msg, not) {
			t.Errorf("error holds an old line %q:\n%s", not, msg)
		}
	}
	if !strings.Contains(string(out), "line101") || !strings.Contains(string(out), "line130") {
		t.Errorf("stdout not returned on error: %q", out)
	}
	if strings.Contains(string(out), "oops") {
		t.Errorf("stderr mixed into stdout: %q", out)
	}
}

func TestStdinAndStdout(t *testing.T) {
	out, err := Real{}.Run(context.Background(), []byte("hello\n"), "cat")
	if err != nil || string(out) != "hello\n" {
		t.Fatalf("got %q, %v", out, err)
	}
}

func TestMissingCommandIsNamed(t *testing.T) {
	_, err := Real{}.Run(context.Background(), nil, "no-such-command-here", "x")
	if err == nil || !strings.Contains(err.Error(), "no-such-command-here x") {
		t.Fatalf("got %v", err)
	}
}

func TestZeroLimitIsOneMinute(t *testing.T) {
	if got := (Real{}).limit(t.Context()); got != time.Minute {
		t.Fatalf("got %v", got)
	}
}

// Killing CRIU half way breaks the connections of a pod, so its caller has to be able to give more time.
func TestACallerCanSetTheLimit(t *testing.T) {
	r := Real{Limit: time.Nanosecond}
	if _, err := r.Run(WithLimit(t.Context(), time.Minute), nil, "sh", "-c", "exit 0"); err != nil {
		t.Errorf("more time: %v", err)
	}
	if _, err := (Real{Limit: time.Minute}).Run(WithLimit(t.Context(), time.Nanosecond), nil, "sh", "-c", "sleep 9"); !errors.Is(err, context.DeadlineExceeded) {
		t.Errorf("less time: %v", err)
	}
}

func TestFakeRecordsAnswersAndFails(t *testing.T) {
	boom := errors.New("boom")
	f := &Fake{}
	f.Answer("runc list", []byte("short"), nil)
	f.Answer("runc list -q", []byte("long"), nil)
	f.FailNth(3, boom)

	ctx := context.Background()
	stdin := []byte("in")
	out, err := f.Run(ctx, stdin, "runc", "list", "-q")
	if string(out) != "long" || err != nil {
		t.Fatalf("longest prefix: %q %v", out, err)
	}
	stdin[0] = 'X' // the record must not change afterwards
	if out, err = f.Run(ctx, nil, "runc", "list"); string(out) != "short" || err != nil {
		t.Fatalf("prefix: %q %v", out, err)
	}
	if _, err = f.Run(ctx, nil, "other"); !errors.Is(err, boom) || !strings.Contains(err.Error(), "other") {
		t.Fatalf("third call: %v", err)
	}
	if out, err = f.Run(ctx, nil, "unknown"); out != nil || err != nil {
		t.Fatalf("no answer set: %q %v", out, err)
	}
	var lines []string
	for _, c := range f.Calls() {
		lines = append(lines, c.Line())
	}
	if got := strings.Join(lines, "|"); got != "runc list -q|runc list|other|unknown" {
		t.Fatalf("calls: %s", got)
	}
	if got := string(f.Calls()[0].Stdin); got != "in" {
		t.Fatalf("stdin: %q", got)
	}
}

// Env is added to the environment, and its PATH is where the command itself is looked up.
func TestEnv(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "only-here"), []byte("#!/bin/sh\necho $GREETING $HOME\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	r := Real{Env: []string{"GREETING=hi", "PATH=" + dir + ":/bin:/usr/bin"}}
	out, err := r.Run(context.Background(), nil, "only-here")
	if err != nil || string(out) != "hi "+os.Getenv("HOME")+"\n" {
		t.Fatalf("got %q, %v", out, err)
	}
	if _, err := (Real{Env: []string{"PATH=" + t.TempDir()}}).Run(context.Background(), nil, "ls"); err == nil {
		t.Fatal("found a command outside the given PATH")
	}
}
