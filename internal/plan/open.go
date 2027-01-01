package plan

import (
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"slices"

	"github.com/abd-ulbasit/kernel-swap/internal/boot"
)

// Open gives the plan only if it may be restored now: the kernel was started for this plan, it is
// the planned kernel, the plan was not used, and every file is as it was sealed.
func Open(dir, cmdline, kernel string) (*Plan, error) {
	p, err := check(dir, cmdline, kernel)
	if err != nil {
		return nil, fmt.Errorf("open the plan in %s: %w", dir, err)
	}
	return p, nil
}

// check looks in the order of the errors in docs/CODE.md.
func check(dir, cmdline, kernel string) (*Plan, error) {
	data, err := os.ReadFile(filepath.Join(dir, planName))
	if errors.Is(err, fs.ErrNotExist) {
		return nil, ErrNone
	}
	id := boot.ID(cmdline)
	switch {
	case id == "":
		return nil, ErrNoID
	case err != nil:
		return nil, fmt.Errorf("%w: %w", ErrDamaged, err)
	}
	p, err := parse(data)
	if err != nil {
		return nil, fmt.Errorf("%w: %s: %w", ErrDamaged, planName, err)
	}
	if id != p.ID {
		return nil, ErrWrongID
	}
	if kernel != p.To {
		return nil, fmt.Errorf("%w: it is for %q, this is %q", ErrWrongKernel, p.To, kernel)
	}
	for _, mark := range []string{usedName, doneName} {
		// A mark that cannot be looked at counts as there.
		if err := absent(filepath.Join(dir, mark)); err != nil {
			return nil, fmt.Errorf("%w: %w", ErrUsed, err)
		}
	}
	if err := compare(dir, p.Files); err != nil {
		return nil, fmt.Errorf("%w: %w", ErrDamaged, err)
	}
	return p, nil
}

// compare looks at the folder with the plan and names the first file that differs.
func compare(dir string, want map[string]File) error {
	found := map[string]bool{}
	err := walk(dir, func(name, path string) error {
		expected, ok := want[name]
		if !ok {
			return fmt.Errorf("%s is not in the plan", name)
		}
		got, err := sum(path, func() {})
		if err != nil {
			return err
		}
		if got != expected {
			return fmt.Errorf("%s has changed", name)
		}
		found[name] = true
		return nil
	}, func(string) {})
	if err != nil {
		return err
	}
	for _, name := range slices.Sorted(maps.Keys(want)) {
		if !found[name] {
			return fmt.Errorf("%s is missing", name)
		}
	}
	return nil
}
