package plan

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
)

// Create makes the images folder, readable only by root because images hold pod memory, and puts
// the marker in it. An empty folder is taken over: a crash during Create or Destroy leaves one.
func Create(dir string) error {
	if err := create(dir); err != nil {
		return fmt.Errorf("create the images folder %s: %w", dir, err)
	}
	return nil
}

// Real says why dir cannot be the images folder, "" if it can. A link to a larger disk is a natural idea, but
// Destroy never follows one: what it deletes has to be where it was told.
func Real(dir string) string {
	info, err := os.Lstat(dir)
	switch {
	case errors.Is(err, fs.ErrNotExist):
		return ""
	case err != nil:
		return err.Error()
	case !info.IsDir():
		return dir + " has to be a folder itself, not a link or a file: to have it on another disk, mount that disk there"
	}
	return ""
}

func create(dir string) error {
	if why := Real(dir); why != "" {
		return errors.New(why)
	}
	if err := os.Mkdir(dir, 0o700); err != nil {
		if !errors.Is(err, fs.ErrExist) {
			return err
		}
		if entries, readErr := os.ReadDir(dir); readErr != nil || len(entries) > 0 {
			return fmt.Errorf("it is there already and not empty: %w", err)
		}
	}
	if err := os.Chmod(dir, 0o700); err != nil {
		return err
	}
	marker := filepath.Join(dir, markerName)
	if err := disk.write(marker, nil, true); err != nil {
		return err
	}
	// The order of these three does not matter: nothing uses the folder before Create has returned.
	for _, path := range []string{marker, dir, filepath.Dir(dir)} {
		if err := disk.sync(path); err != nil {
			return err
		}
	}
	return nil
}

// marked says whether Create made this folder.
func marked(dir string) error {
	m, err := os.Lstat(filepath.Join(dir, markerName))
	if err != nil || !m.Mode().IsRegular() {
		return fmt.Errorf("it has no marker %s, so Create did not make it", markerName)
	}
	return nil
}

// MarkUsed is called before any restored process runs, so that no image ever runs twice.
// The mark is on the disk when it returns.
func MarkUsed(dir string) error {
	err := mark(dir, usedName)
	switch {
	case errors.Is(err, fs.ErrExist):
		err = fmt.Errorf("%w: %w", ErrUsed, err)
	case err != nil:
		// The mark may be missing, or gone after a power cut: take the plan away instead. If that
		// fails too, the disk takes no writes, and the next MarkUsed fails the same way.
		err = errors.Join(err, discard(dir))
	}
	if err != nil {
		return fmt.Errorf("mark the plan in %s used: %w", dir, err)
	}
	return nil
}

// Discard ends the life of a sealed plan, quickly: plan.json is gone, and that is synced. The
// images stay until Destroy. It is called before k3s starts, so that a plan never meets newer
// files. A folder without a plan, or no folder, is fine.
func Discard(dir string) error {
	if err := discard(dir); err != nil {
		return fmt.Errorf("discard the plan in %s: %w", dir, err)
	}
	return nil
}

func discard(dir string) error {
	if _, err := os.Lstat(dir); errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	if err := disk.remove(filepath.Join(dir, planName)); err != nil {
		return err
	}
	return disk.sync(dir)
}

// MarkDone records that the restore was compared and accepted. Only a used plan can be done.
func MarkDone(dir string) error {
	_, err := os.Lstat(filepath.Join(dir, usedName))
	if err == nil {
		err = mark(dir, doneName)
	}
	if err != nil {
		return fmt.Errorf("mark the plan in %s done: %w", dir, err)
	}
	return nil
}

// mark makes an empty file, once. It stays if a sync fails: a mark too many is safe.
func mark(dir, name string) error {
	path := filepath.Join(dir, name)
	if err := disk.write(path, nil, true); err != nil {
		return err
	}
	if err := disk.sync(path); err != nil {
		return err
	}
	return disk.sync(dir)
}

// Destroy deletes the images folder. plan.json goes first, and that is synced, so a half deleted
// folder can never be restored. A folder that is already gone is fine.
func Destroy(dir string) error {
	if err := destroy(dir); err != nil {
		return fmt.Errorf("destroy the images folder %q: %w", dir, err)
	}
	return nil
}

func destroy(dir string) error {
	// Clean turns "" into ".", and "//" into "/".
	clean := filepath.Clean(dir)
	if clean == "." || clean == string(filepath.Separator) {
		return errors.New("that is never an images folder")
	}
	info, err := os.Lstat(clean)
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	if !info.IsDir() {
		return errors.New("it is not a folder")
	}
	if err := marked(clean); err != nil {
		return err
	}
	return empty(clean)
}

// empty removes the content and then the folder. The marker goes last, so that a Destroy cut
// short by a crash can be run again.
func empty(dir string) error {
	if err := disk.remove(filepath.Join(dir, planName)); err != nil {
		return err
	}
	if err := disk.sync(dir); err != nil {
		return err
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		return err
	}
	for _, entry := range entries {
		if entry.Name() == markerName {
			continue
		}
		if err := disk.remove(filepath.Join(dir, entry.Name())); err != nil {
			return err
		}
	}
	for _, path := range []string{filepath.Join(dir, markerName), dir} {
		if err := disk.remove(path); err != nil {
			return err
		}
	}
	return disk.sync(filepath.Dir(dir))
}
