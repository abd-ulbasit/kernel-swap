package save

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
)

// criuConf holds the settings of CRIU that runc has no flag for. A file that was deleted and is still
// open is in no folder, so CRIU keeps it in the images, but only up to 1 MiB if nobody says more. A
// database holds such files of 16 MB.
const (
	criuConf     = "criu.conf"
	criuConfText = "tcp-established\nfile-locks\nghost-limit 2G\n"
)

// useCriuConf adds the label with which runc finds that file. It is read in place of the usual one.
func useCriuConf(config map[string]any, file string) error {
	labels, ok := config["labels"].([]any)
	if !ok && config["labels"] != nil {
		return errors.New("its labels are not a list")
	}
	config["labels"] = append(labels, "org.criu.config="+file)
	return nil
}

// fixStates rewrites runc's state files for the save, keeping a copy of each.
func (s saver) fixStates(list []target) error {
	if err := os.WriteFile(filepath.Join(s.dir, criuConf), []byte(criuConfText), 0o600); err != nil {
		return err
	}
	for _, t := range list {
		if err := s.fixState(t); err != nil {
			return fmt.Errorf("fix the mount names of pod %s, container %s: %w", t.pod, t.c.ID, err)
		}
	}
	return nil
}

func (s saver) fixState(t target) error {
	file := s.l.Path(filepath.Join(RuncRoot, t.c.ID, "state.json"))
	data, err := os.ReadFile(file)
	if err != nil {
		return err
	}
	state, err := ReadJSON(data)
	if err != nil {
		return fmt.Errorf("%s: %w", file, err)
	}
	config, _ := state["config"].(map[string]any)
	if _, err := FixDestinations(config["mounts"], filepath.Join(t.c.Bundle, "rootfs")); err != nil {
		return err
	}
	if err := useCriuConf(config, filepath.Join(s.dir, criuConf)); err != nil {
		return fmt.Errorf("%s: %w", file, err)
	}
	out, err := WriteJSON(state)
	if err != nil {
		return err
	}
	// The copy is complete before the original is touched.
	if err := os.MkdirAll(filepath.Join(s.dir, "state"), 0o700); err != nil {
		return err
	}
	if err := Replace(filepath.Join(s.dir, "state", t.c.ID+".json"), data); err != nil {
		return err
	}
	return Replace(file, out)
}

// Replace writes a whole file in one step, so that a half written one is never read.
func Replace(file string, data []byte) error {
	tmp := file + ".new"
	if err := os.WriteFile(tmp, data, 0o600); err != nil {
		return err
	}
	return os.Rename(tmp, file)
}
