package plan

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
)

// Seal sums and syncs every file below dir, then writes plan.json. The rename is the moment the
// plan starts to exist. It sets p.Version and p.Files. If it returns an error there is no plan.
func Seal(dir string, p *Plan) error {
	if err := seal(dir, p); err != nil {
		return fmt.Errorf("seal the plan in %s: %w", dir, err)
	}
	return nil
}

func seal(dir string, p *Plan) error {
	if !validID(p.ID) {
		return fmt.Errorf("ID %q is not 32 hex characters", p.ID)
	}
	// A folder without the marker could never be destroyed, and images hold pod memory.
	if err := marked(dir); err != nil {
		return err
	}
	// An old plan or mark would be mixed up with the new one.
	for _, name := range []string{planName, usedName, doneName} {
		if err := absent(filepath.Join(dir, name)); err != nil {
			return err
		}
	}
	files, err := sumAndSync(dir)
	if err != nil {
		return err
	}
	p.Version, p.Files = version, files
	data, err := json.Marshal(p)
	if err != nil {
		return err
	}
	return publish(dir, withChecksum(data))
}

func absent(path string) error {
	_, err := os.Lstat(path)
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	return fmt.Errorf("%s is there already", filepath.Base(path))
}

// sumAndSync also syncs the folders, because a synced file whose name is lost is lost.
// The order of these syncs does not matter: plan.json is written only after all of them.
func sumAndSync(dir string) (map[string]File, error) {
	files := map[string]File{}
	var folders []string
	err := walk(dir, func(name, path string) error {
		if !validName(name) {
			return fmt.Errorf("file name %q cannot be stored in the plan", name)
		}
		f, err := sum(path)
		if err != nil {
			return err
		}
		files[name] = f
		return disk.sync(path)
	}, func(path string) { folders = append(folders, path) })
	if err != nil {
		return nil, err
	}
	for _, folder := range folders {
		if err := disk.sync(folder); err != nil {
			return nil, err
		}
	}
	return files, nil
}

// publish puts plan.json in place in one step: all of it or nothing.
func publish(dir string, data []byte) error {
	tmp, final := filepath.Join(dir, tmpName), filepath.Join(dir, planName)
	if err := disk.write(tmp, data, false); err != nil {
		return err
	}
	if err := disk.sync(tmp); err != nil {
		return err
	}
	if err := disk.rename(tmp, final); err != nil {
		return err
	}
	if err := disk.sync(dir); err != nil {
		// The caller is told that sealing failed, so no plan may stay behind.
		return errors.Join(err, disk.remove(final))
	}
	return nil
}
