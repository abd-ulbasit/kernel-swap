package save

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"strings"
	"syscall"
)

// maxLinks is the same limit as the kernel's.
const maxLinks = 40

// ResolveDest is the name runc really mounts on: dest with the links of the image followed inside
// rootfs, never out of it. An image may link /var/run to /run, and CRIU looks under that name.
func ResolveDest(rootfs, dest string) (string, error) {
	parts, done, links := strings.Split(dest, "/"), "/", 0
	for len(parts) > 0 {
		part := parts[0]
		parts = parts[1:]
		if part == "" || part == "." {
			continue
		}
		if part == ".." {
			done = path.Dir(done) // the parent of / is /
			continue
		}
		next := path.Join(done, part)
		full := filepath.Join(rootfs, next)
		info, err := os.Lstat(full)
		if errors.Is(err, fs.ErrNotExist) || errors.Is(err, syscall.ENOTDIR) {
			done = next // runc will make it
			continue
		}
		if err != nil {
			return "", err
		}
		if info.Mode()&fs.ModeSymlink == 0 {
			done = next
			continue
		}
		if links++; links > maxLinks {
			return "", fmt.Errorf("too many links under %s for %s", rootfs, dest)
		}
		target, err := os.Readlink(full)
		if err != nil {
			return "", err
		}
		if path.IsAbs(target) {
			done = "/"
		}
		parts = append(strings.Split(target, "/"), parts...)
	}
	return done, nil
}

// ReadJSON keeps every number as it was written: a large limit must not be rounded.
func ReadJSON(data []byte) (map[string]any, error) {
	d := json.NewDecoder(bytes.NewReader(data))
	d.UseNumber()
	var out map[string]any
	if err := d.Decode(&out); err != nil {
		return nil, err
	}
	return out, nil
}

// WriteJSON writes it back without changing <, > and &.
func WriteJSON(v any) ([]byte, error) {
	var b bytes.Buffer
	e := json.NewEncoder(&b)
	e.SetEscapeHTML(false)
	if err := e.Encode(v); err != nil {
		return nil, err
	}
	return b.Bytes(), nil
}

// FixDestinations resolves the destinations in a list of mounts, and reports whether one changed.
func FixDestinations(mounts any, rootfs string) (bool, error) {
	list, ok := mounts.([]any)
	if !ok {
		return false, errors.New("no list of mounts")
	}
	changed := false
	for _, item := range list {
		m, ok := item.(map[string]any)
		dest, isText := m["destination"].(string)
		if !ok || !isText {
			return false, errors.New("a mount without a destination")
		}
		real, err := ResolveDest(rootfs, dest)
		if err != nil {
			return false, err
		}
		if real != path.Clean(dest) {
			m["destination"], changed = real, true
		}
	}
	return changed, nil
}

// fixStates rewrites runc's state files, keeping a copy of each file it changes.
func (s saver) fixStates(list []target) error {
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
	changed, err := FixDestinations(config["mounts"], filepath.Join(t.c.Bundle, "rootfs"))
	if err != nil || !changed {
		return err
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
