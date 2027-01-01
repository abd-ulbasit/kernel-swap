package main

import (
	"context"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"syscall"
	"testing"

	"github.com/abd-ulbasit/kernel-swap/internal/boot"
	"github.com/abd-ulbasit/kernel-swap/internal/restore"
)

// someProgram is where the user happens to have the program.
func someProgram(t *testing.T, text string) string {
	path := filepath.Join(t.TempDir(), "kernel-swap")
	put(t, path, text)
	return path
}

func TestPrepare(t *testing.T) {
	m, f := newReal(t)
	binary := someProgram(t, "version 1")
	must(t, m.prepare(context.Background(), binary))
	first := lines(f)
	must(t, m.prepare(context.Background(), binary))
	for _, line := range lines(f)[len(first):] {
		if !strings.HasPrefix(line, "systemctl is-enabled ") && !strings.HasPrefix(line, "sync -f ") {
			t.Errorf("the second time there is nothing to change: %q", line)
		}
	}
	want := []string{"systemctl daemon-reload", "systemctl enable kernel-swap-boot.service kernel-swap-hold.service"}
	if got := first[len(first)-3 : len(first)-1]; !slices.Equal(got, want) {
		t.Errorf("%q", got)
	}
	for _, file := range []string{"kernel-swap-hold.service", "kernel-swap-boot.service", "k3s.service.d/kernel-swap.conf"} {
		if got := get(m.l.Path("/etc/systemd/system/" + file)); got != boot.Units()[file] {
			t.Errorf("%s: %s", file, got)
		}
	}
	if got := get(m.l.Path("/etc/criu/runc.conf")); got != "tcp-established\nfile-locks\naction-script "+restore.ScriptPath+"\n" {
		t.Errorf("runc.conf: %q", got)
	}
	if got := m.notPrepared(context.Background(), binary); len(got) != 0 {
		t.Errorf("prepared, but: %q", got)
	}
}

// The user's copy may lie in /tmp, which is empty after the jump. Then both units would fail, and all
// pods would start anew.
func TestTheUnitsStartACopyThatStays(t *testing.T) {
	old := syscall.Umask(0o077) // as root has it on some machines
	defer syscall.Umask(old)
	m, _ := newReal(t)
	binary := someProgram(t, "version 1")
	must(t, m.prepare(context.Background(), binary))
	must(t, os.Remove(binary))
	for path, want := range map[string]string{boot.Program: "version 1", restore.ScriptPath: restore.Script} {
		info, err := os.Stat(m.l.Path(path))
		must(t, err)
		if get(m.l.Path(path)) != want || info.Mode().Perm() != 0o755 {
			t.Errorf("%s: %v %q", path, info.Mode(), get(m.l.Path(path)))
		}
	}
}

func TestPrepareKeepsAnOtherConfig(t *testing.T) {
	m, f := newReal(t)
	put(t, m.l.Path("/etc/criu/runc.conf"), "shell-job\n")
	err := m.prepare(context.Background(), someProgram(t, "x"))
	if err == nil || !strings.Contains(err.Error(), "runc.conf") || get(m.l.Path("/etc/criu/runc.conf")) != "shell-job\n" || len(f.Calls()) != 0 {
		t.Fatalf("%v, %q", err, lines(f))
	}
}

// Without one of these nothing would bring the pods back after the jump, or another version would.
func TestNotPrepared(t *testing.T) {
	m, f := newReal(t)
	one := someProgram(t, "version 1")
	if got := m.notPrepared(context.Background(), one); len(got) == 0 {
		t.Fatal("nothing is installed")
	}
	must(t, m.prepare(context.Background(), one))
	want := func(what, part string) {
		t.Helper()
		if got := m.notPrepared(context.Background(), one); len(got) != 1 || !strings.Contains(got[0], part) {
			t.Errorf("%s: %q", what, got)
		}
	}
	files, err := toInstall(one)
	must(t, err)
	for _, file := range files {
		must(t, os.Rename(m.l.Path(file.path), m.l.Path(file.path)+".away"))
		want("missing", file.path)
		must(t, os.Rename(m.l.Path(file.path)+".away", m.l.Path(file.path)))
		must(t, os.Chmod(m.l.Path(file.path), 0o600))
		want("nobody may run it", file.path)
		must(t, os.Chmod(m.l.Path(file.path), file.mode))
	}
	put(t, one, "version 2")
	want("a newer program", boot.Program)
	put(t, one, "version 1")
	f.FailNth(len(f.Calls())+1, boom)
	want("not enabled", "is not enabled")
}

// A node that an older version prepared is refused until "prepare" ran again. So that must work.
func TestPrepareReplacesWhatAnOlderVersionWrote(t *testing.T) {
	m, _ := newReal(t)
	put(t, m.l.Path(criuConfPath), "tcp-established\nfile-locks\n")
	must(t, m.prepare(context.Background(), someProgram(t, "version 2")))
	if got := get(m.l.Path(criuConfPath)); got != criuConf {
		t.Errorf("runc.conf: %q", got)
	}
}
