// Package quiet stops all disk traffic of the machine for the moment of the jump.
//
// Why: "kexec -e" shuts the disk down and then switches the CPUs off one by one. Switching a CPU off
// waits until the disk requests of that CPU are answered. A virtio disk that was shut down answers
// none, so one request on its way at the wrong moment stops the old kernel for ever, after the
// point of no return. A sync alone does not help: other programs go on writing. See docs/FINDINGS.md.
// The writes are also where a broken disk shows. An error that nobody hears of before the jump is lost.
// A disk that never answers must not hold the machine for ever: see patient.go.
// If this package were wrong, the machine would hang at the jump and somebody would have to
// switch it off and on. Or, if the way back were wrong, all programs of the node would stay frozen.
package quiet

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync/atomic"
	"time"

	"github.com/abd-ulbasit/kernel-swap/internal/node"
	"github.com/abd-ulbasit/kernel-swap/internal/run"
)

const (
	groups   = "/sys/fs/cgroup"
	ownGroup = "kernel-swap"
	// limit is how long the requests to a disk may take.
	limit = 10 * time.Second
	step  = 20 * time.Millisecond
	// looks: a disk is quiet when this many looks in a row find nothing.
	looks = 5
)

// Tests replace these two. freezeLimit is longer than limit: a program that waits for its own writes
// stops only after them.
var (
	wait        = time.Sleep
	freezeLimit = time.Minute
)

type maker struct {
	ctx     context.Context
	limited context.Context // ends with the one limit for all that waits for a disk
	limit   time.Duration   // that limit
	r       run.Runner
	root    string
	undo    []func() error // in the order done
	jobs    []*job         // all that wait for a disk
	first   *job
	stuck   bool        // one of them has not ended, and its process is still in our group
	lost    atomic.Bool // a disk did not take a write, or never said so
}

// Make freezes every other program, writes everything out and waits until no disk has a request.
// back takes it all back. After an error it was called already.
// Until then this process must not write a file, or the disk is no longer quiet.
func Make(ctx context.Context, r run.Runner, root string) (back func() error, err error) {
	// The way back must work after a cancel, and with everything frozen nobody else can do it.
	m := &maker{ctx: ctx, r: r, root: root}
	defer m.within(answer)()
	done := false
	defer func() {
		if !done {
			err = errors.Join(err, m.back())
		}
	}()
	// Most is written while everybody runs, so that the machine does not stand still for long.
	for _, do := range []func() error{m.keepOOMAway, m.leaveGroup, m.writeMost, m.stopDiscards, m.freeze, m.endMost, m.writeRest, m.sync, m.drain, m.forget} {
		err := ctx.Err()
		if err == nil {
			err = do()
		}
		if err != nil {
			return nil, fmt.Errorf("make the disks quiet: %w", err)
		}
	}
	done = true
	return m.back, nil
}

// within sets one limit for everything that waits for a disk from now on. Each command with a limit of
// its own once made seven minutes of it.
func (m *maker) within(limit time.Duration) (stop func()) {
	m.limit = limit
	m.limited, stop = context.WithTimeout(m.ctx, limit)
	return stop
}

func (m *maker) back() error {
	m.ctx = context.WithoutCancel(m.ctx)
	limit := answer
	if m.unanswered() {
		limit = grace // it had its time already
	}
	defer m.within(limit)()
	var errs []error
	for _, undo := range slices.Backward(m.undo) {
		errs = append(errs, undo())
	}
	m.undo = nil
	return errors.Join(errs...)
}

func (m *maker) path(parts ...string) string {
	return filepath.Join(append([]string{m.root}, parts...)...)
}

// sync is for the file systems that write does not know.
func (m *maker) sync() error {
	return m.end(m.start("sync", func(ctx context.Context) error {
		_, err := m.r.Run(ctx, nil, "sync")
		return err
	}))
}

// keepOOMAway: if this process were killed now, nobody would wake the others.
func (m *maker) keepOOMAway() error {
	return os.WriteFile(m.path("/proc/self/oom_score_adj"), []byte("-1000"), 0o644)
}

// stopDiscards: btrfs tells the disk about freed space later, from the kernel, long after a sync.
func (m *maker) stopDiscards() error {
	mounts, err := m.mounts()
	if err != nil {
		return err
	}
	done := map[string]bool{} // many mounts share one file system
	for _, mount := range mounts {
		options := strings.Split(mount.Options, ",")
		// Not through a read-only mount: that would make the whole file system read-only, also where it
		// is mounted for writing. One with no other mount frees no space.
		if done[mount.Source] || !slices.Contains(options, "discard=async") || slices.Contains(options, "ro") {
			continue
		}
		done[mount.Source] = true
		m.undo = append(m.undo, func() error { return m.remount(mount, "discard=async") })
		if err := m.remount(mount, "nodiscard"); err != nil {
			return err
		}
	}
	return nil
}

// mountOnly are the options of one mount. A remount that leaves them out would take them away.
var mountOnly = []string{"rw", "nosuid", "nodev", "noexec", "noatime", "nodiratime", "relatime", "nosymfollow"}

func (m *maker) remount(mount node.Mount, option string) error {
	options := []string{"remount"}
	for _, o := range strings.Split(mount.Options, ",") {
		if slices.Contains(mountOnly, o) {
			options = append(options, o)
		}
	}
	// It waits for all that is being written there.
	return m.end(m.start("remount "+mount.Target+" with "+option, func(ctx context.Context) error {
		// With both the disk and the folder given, mount does not look into fstab.
		_, err := m.r.Run(ctx, nil, "mount", "-o", strings.Join(append(options, option), ","), "--", mount.Source, mount.Target)
		return err
	}))
}

// leaveGroup moves this process into a group of its own, so that the freeze does not stop it, nor any
// program that it starts from now on.
func (m *maker) leaveGroup() error {
	data, err := os.ReadFile(m.path("/proc/self/cgroup"))
	if err != nil {
		return err
	}
	old, ok := strings.CutPrefix(strings.TrimSpace(string(data)), "0::/")
	if !ok || strings.Contains(old, "\n") || slices.Contains(strings.Split(old, "/"), "..") {
		return fmt.Errorf("own cgroup is %q, want one line of cgroup v2", data)
	}
	own := m.path(groups, ownGroup)
	if err := os.Mkdir(own, 0o755); err != nil && !errors.Is(err, os.ErrExist) {
		return err
	}
	m.undo = append(m.undo, func() error {
		// The old group may be gone: systemd removes the group of a unit that has no process left.
		err := enter(m.path(groups, old))
		if m.stuck {
			return err // the next swap uses the group again
		}
		return errors.Join(err, os.Remove(own))
	})
	return enter(own)
}

func enter(group string) error {
	return os.WriteFile(filepath.Join(group, "cgroup.procs"), []byte(strconv.Itoa(os.Getpid())), 0o644)
}

// freeze stops every program outside our group, also systemd: one that wakes up could read the disk.
func (m *maker) freeze() error {
	files, err := filepath.Glob(m.path(groups, "*", "cgroup.freeze"))
	if err != nil {
		return err
	}
	var frozen []string
	for _, file := range files {
		if filepath.Base(filepath.Dir(file)) == ownGroup {
			continue
		}
		data, err := os.ReadFile(file)
		if err != nil {
			return err
		}
		if strings.TrimSpace(string(data)) == "1" {
			continue // somebody else froze it, and only they know when it may run
		}
		m.undo = append(m.undo, func() error { return os.WriteFile(file, []byte("0"), 0o644) })
		if err := os.WriteFile(file, []byte("1"), 0o644); err != nil {
			return err
		}
		frozen = append(frozen, filepath.Join(filepath.Dir(file), "cgroup.events"))
	}
	if len(frozen) == 0 {
		return fmt.Errorf("no cgroup to freeze below %s", m.path(groups))
	}
	return m.until(1, freezeLimit, func() (string, error) { return running(frozen) })
}

// running names a group that is not frozen yet. A program that waits for the disk stops only after that.
func running(events []string) (string, error) {
	for _, file := range events {
		data, err := os.ReadFile(file)
		if err != nil {
			return "", err
		}
		if !slices.Contains(strings.Split(string(data), "\n"), "frozen 1") {
			return filepath.Base(filepath.Dir(file)) + " still runs", nil
		}
	}
	return "", nil
}

// drain waits until no disk has a request on its way.
func (m *maker) drain() error {
	files, err := filepath.Glob(m.path("/sys/block/*/inflight"))
	if err != nil {
		return err
	}
	if len(files) == 0 {
		return fmt.Errorf("no disk below %s", m.path("/sys/block"))
	}
	return m.until(looks, limit, func() (string, error) { return busy(files) })
}

// busy names a disk with requests. The file holds two numbers, for reads and for writes.
func busy(files []string) (string, error) {
	for _, file := range files {
		data, err := os.ReadFile(file)
		if err != nil {
			return "", err
		}
		if !slices.Equal(strings.Fields(string(data)), []string{"0", "0"}) {
			return fmt.Sprintf("disk %s is busy: %q", filepath.Base(filepath.Dir(file)), strings.TrimSpace(string(data))), nil
		}
	}
	return "", nil
}

// until looks again and again until look finds nothing to complain about, times in a row.
func (m *maker) until(times int, limit time.Duration, look func() (string, error)) error {
	good := 0
	for spent := time.Duration(0); ; spent += step {
		why, err := look()
		if err != nil {
			return err
		}
		if good++; why != "" {
			good = 0
		}
		if good == times {
			return nil
		}
		if err := m.ctx.Err(); err != nil {
			return err
		}
		if spent >= limit {
			return fmt.Errorf("after %s: %s", limit, why)
		}
		wait(step)
	}
}
