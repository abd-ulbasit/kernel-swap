package main

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"slices"

	"github.com/abd-ulbasit/kernel-swap/internal/boot"
)

const (
	unitDir = "/etc/systemd/system"
	// criuConf makes runc pass these to CRIU also when the shim, not us, asks for the restore.
	criuConfPath = "/etc/criu/runc.conf"
	criuConf     = "tcp-established\nfile-locks\n"
)

// prepare installs the two boot units and CRIU's settings. It can run again. It never changes a
// CRIU config that someone else wrote.
func (m *real) prepare(ctx context.Context, binary string) error {
	old, err := os.ReadFile(m.l.Path(criuConfPath))
	if err == nil && string(old) != criuConf {
		return fmt.Errorf("%s is there with other content and is not overwritten: it must hold exactly %q", criuConfPath, criuConf)
	}
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	// Nothing to do, so no reload either: one can put a pod's CPU weight back to 100, see internal/units.
	if len(m.notPrepared(ctx, binary)) == 0 {
		return nil
	}
	units := boot.Units(binary)
	files := map[string]string{criuConfPath: criuConf}
	for name, text := range units {
		files[unitDir+"/"+name] = text
	}
	for path, text := range files {
		// The drop-in for k3s is in a folder of its own.
		if err := os.MkdirAll(filepath.Dir(m.l.Path(path)), 0o755); err != nil {
			return err
		}
		if err := os.WriteFile(m.l.Path(path), []byte(text), 0o644); err != nil {
			return err
		}
	}
	if err := m.command(ctx, "systemctl", "daemon-reload"); err != nil {
		return err
	}
	return m.command(ctx, "systemctl", append([]string{"enable"}, services(units)...)...)
}

// services are the units that can be enabled. A drop-in works without.
func services(units map[string]string) []string {
	return slices.DeleteFunc(slices.Sorted(maps.Keys(units)), func(name string) bool {
		return filepath.Ext(name) != ".service"
	})
}

// notPrepared lists what is missing. Without the boot units nothing restores after the jump.
func (m *real) notPrepared(ctx context.Context, binary string) []string {
	var out []string
	units := boot.Units(binary)
	for _, name := range slices.Sorted(maps.Keys(units)) {
		if data, err := os.ReadFile(m.l.Path(unitDir + "/" + name)); err != nil || string(data) != units[name] {
			out = append(out, "run \"kernel-swap prepare\": "+name+" is missing or starts another program")
		} else if !slices.Contains(services(units), name) {
			continue
		} else if err := m.command(ctx, "systemctl", "is-enabled", name); err != nil {
			out = append(out, fmt.Sprintf("run \"kernel-swap prepare\": %s is not enabled: %v", name, err))
		}
	}
	if data, err := os.ReadFile(m.l.Path(criuConfPath)); err != nil || string(data) != criuConf {
		out = append(out, "run \"kernel-swap prepare\": "+criuConfPath+" does not hold our settings")
	}
	return out
}
