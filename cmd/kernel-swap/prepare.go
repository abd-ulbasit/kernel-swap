package main

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"time"

	"github.com/abd-ulbasit/kernel-swap/internal/boot"
	"github.com/abd-ulbasit/kernel-swap/internal/restore"
	"github.com/abd-ulbasit/kernel-swap/internal/run"
)

const (
	unitDir = "/etc/systemd/system"
	// criuConf makes runc pass these to CRIU also when the shim, not us, asks for the restore.
	criuConfPath = "/etc/criu/runc.conf"
	criuConf     = "tcp-established\nfile-locks\naction-script " + restore.ScriptPath + "\n"
	// olderConf is what an older version of this program wrote there.
	olderConf = "tcp-established\nfile-locks\n"
)

// installed is one file that prepare writes.
type installed struct {
	path string
	data []byte
	mode os.FileMode
}

// toInstall lists the files: a copy of this program, the script that CRIU runs, CRIU's settings, and
// the units. binary is where this program lies now.
func toInstall(binary string) ([]installed, error) {
	program, err := os.ReadFile(binary)
	if err != nil {
		return nil, err
	}
	out := []installed{
		{boot.Program, program, 0o755},
		{restore.ScriptPath, []byte(restore.Script), 0o755},
		{criuConfPath, []byte(criuConf), 0o644},
	}
	units := boot.Units()
	for _, name := range slices.Sorted(maps.Keys(units)) {
		out = append(out, installed{unitDir + "/" + name, []byte(units[name]), 0o644})
	}
	return out, nil
}

// prepare installs all that the boot after the jump needs. It can run again. It never changes a CRIU
// config that someone else wrote.
func (m *real) prepare(ctx context.Context, binary string) error {
	old, err := os.ReadFile(m.l.Path(criuConfPath))
	if err == nil && string(old) != criuConf && string(old) != olderConf {
		return fmt.Errorf("%s is there with other content and is not overwritten: it must hold exactly %q", criuConfPath, criuConf)
	}
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	files, err := toInstall(binary)
	if err != nil {
		return err
	}
	// Nothing to do, so no reload either: one can put a pod's CPU weight back to 100, see internal/units.
	if len(m.notPrepared(ctx, binary)) > 0 {
		if err := m.putInPlace(ctx, files); err != nil {
			return err
		}
	}
	// Also when all was there: an earlier prepare may have been stopped before this line.
	return m.makeSafe(ctx, files)
}

func (m *real) putInPlace(ctx context.Context, files []installed) error {
	for _, f := range files {
		if err := install(m.l.Path(f.path), f.data, f.mode); err != nil {
			return err
		}
	}
	if err := m.command(ctx, "systemctl", "daemon-reload"); err != nil {
		return err
	}
	return m.command(ctx, "systemctl", append([]string{"enable"}, services()...)...)
}

// syncLimit: nothing stands still while prepare waits for a busy disk, so it may take its time.
const syncLimit = 10 * time.Minute

// makeSafe writes out the file systems that prepare wrote to. Until then a power cut can take back a
// name, a new folder, or a link that systemd made, although each file was written. One call for a whole
// file system cannot forget one of them, as a sync of each folder could: which links there are is
// systemd's business. "sync -f" also says when a disk did not take it, a plain "sync" does not.
func (m *real) makeSafe(ctx context.Context, files []installed) error {
	var folders []string // the links are below the one of the units
	for _, f := range files {
		folders = append(folders, filepath.Dir(m.l.Path(f.path)))
	}
	slices.Sort(folders)
	return m.command(run.WithLimit(ctx, syncLimit), "sync", append([]string{"-f"}, slices.Compact(folders)...)...)
}

// install puts a whole file in place. The program may be running while it is replaced. Its own sync is
// for a cut in the middle: without it the new name could lead to an empty file.
func install(path string, data []byte, mode os.FileMode) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	f, err := os.OpenFile(path+".new", os.O_CREATE|os.O_TRUNC|os.O_WRONLY, mode)
	if err != nil {
		return err
	}
	_, err = f.Write(data)
	// The mode again, because the umask may have taken bits away.
	if err := errors.Join(err, f.Chmod(mode), f.Sync(), f.Close()); err != nil {
		return err
	}
	return os.Rename(path+".new", path)
}

// services are the units that can be enabled. A drop-in works without.
func services() []string {
	return slices.DeleteFunc(slices.Sorted(maps.Keys(boot.Units())), func(name string) bool {
		return filepath.Ext(name) != ".service"
	})
}

// notPrepared lists what is missing. Without it nothing restores after the jump, or another version
// of this program reads what this one saved.
func (m *real) notPrepared(ctx context.Context, binary string) []string {
	const ask = "run \"kernel-swap prepare\": "
	files, err := toInstall(binary)
	if err != nil {
		return []string{ask + err.Error()}
	}
	var out []string
	for _, f := range files {
		data, err := os.ReadFile(m.l.Path(f.path))
		info, statErr := os.Stat(m.l.Path(f.path))
		if err != nil || statErr != nil || !bytes.Equal(data, f.data) || info.Mode().Perm() != f.mode {
			out = append(out, ask+f.path+" is missing or is not that of this version")
		}
	}
	if len(out) > 0 {
		return out // what is not there is not enabled either
	}
	for _, name := range services() {
		if err := m.command(ctx, "systemctl", "is-enabled", name); err != nil {
			out = append(out, fmt.Sprintf("%s%s is not enabled: %v", ask, name, err))
		}
	}
	return out
}
