package restore

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/abd-ulbasit/kernel-swap/internal/node"
)

// No program runs before all are back. File locks come back with the program that holds them, so one
// that runs earlier could take a lock of one that is still missing, and change a file that the other
// is half way through changing. CRIU would only wait for the lock, and nobody would notice.
const (
	// Asleep is the mark that tells Script to work. It is in /run, so it ends with the kernel.
	Asleep = "/run/kernel-swap/asleep"
	// ScriptPath is where Script has to be. CRIU's settings name it as action-script.
	ScriptPath = "/usr/local/libexec/kernel-swap/keep-asleep"
)

// Script freezes a container that CRIU has complete, before CRIU lets go of it. runc starts CRIU inside
// the container's group, so CRIU has to leave it first: it would freeze itself and never end.
const Script = `#!/bin/sh
# Part of kernel-swap. CRIU runs this when a container is complete and has not run yet.
# While kernel-swap brings a node back, the container stays frozen until all others are there too.
test "$CRTOOLS_SCRIPT_ACTION" = pre-resume && test -e /run/kernel-swap/asleep || exit 0
read -r line < "/proc/$CRTOOLS_INIT_PID/cgroup" || exit 1
group="/sys/fs/cgroup${line#0::}"
pids=$(cat "$group/cgroup.procs") || exit 1
for pid in $pids; do
	# Programs of the pod have process numbers of their own. Who shares ours is CRIU, or this script.
	if test "/proc/$pid/ns/pid" -ef /proc/self/ns/pid; then
		echo "$pid" > /sys/fs/cgroup/cgroup.procs || exit 1
	fi
done
echo 1 > "$group/cgroup.freeze"
`

// patience is how long a container may take to fall asleep, once it was told to.
var patience = 10 * time.Second

func (x restorer) group(c node.Container, file string) string {
	return filepath.Join(x.l.Path("/sys/fs/cgroup"), c.Cgroup, file)
}

// keepAsleep begins the time in which containers come back frozen.
func (x restorer) keepAsleep() error {
	file := x.l.Path(Asleep)
	if err := os.MkdirAll(filepath.Dir(file), 0o700); err != nil {
		return err
	}
	return os.WriteFile(file, nil, 0o600)
}

// forgetAsleep ends that time after a failed restore: what others restore later is theirs to wake.
func (x restorer) forgetAsleep() error {
	err := os.Remove(x.l.Path(Asleep))
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	return err
}

// wake lets all programs run, once it has seen that none of them ran yet.
func (x restorer) wake() error {
	for _, s := range x.kind(false) {
		if err := x.isAsleep(s.c); err != nil {
			return fmt.Errorf("pod %s/%s, container %q: %w", s.pod.Namespace, s.pod.Name, s.c.Name, err)
		}
	}
	if err := x.pins(); err != nil {
		return err
	}
	errs := []error{os.Remove(x.l.Path(Asleep))}
	for _, s := range x.kind(false) {
		if err := setFile(x.group(s.c, "cgroup.freeze"), "0"); err != nil {
			errs = append(errs, fmt.Errorf("wake pod %s/%s, container %q: %w", s.pod.Namespace, s.pod.Name, s.c.Name, err))
		}
	}
	return errors.Join(errs...)
}

func (x restorer) isAsleep(c node.Container) error {
	told, err := os.ReadFile(x.group(c, "cgroup.freeze"))
	if err != nil {
		return err
	}
	if strings.TrimSpace(string(told)) != "1" {
		return errors.New("it ran before all the others were back, because CRIU did not run " + ScriptPath)
	}
	for end := time.Now().Add(patience); ; time.Sleep(10 * time.Millisecond) {
		events, err := os.ReadFile(x.group(c, "cgroup.events"))
		if err != nil {
			return err
		}
		if slices.Contains(strings.Split(string(events), "\n"), "frozen 1") {
			return nil
		}
		if time.Now().After(end) {
			return fmt.Errorf("it did not stop within %s, so it may have run before all the others were back", patience)
		}
	}
}
