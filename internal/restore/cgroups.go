package restore

import (
	"errors"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/abd-ulbasit/kernel-swap/internal/save"
	"github.com/abd-ulbasit/kernel-swap/internal/units"
)

// cgroups gives every group its saved settings again, parents first. runc and CRIU set only some of
// them, and the kubelet reads all of them when it starts.
func (x restorer) cgroups() error {
	var values map[string]string
	if err := x.readJSON(save.CgroupFile, &values); err != nil {
		return err
	}
	var errs []error
	// systemd first: it writes all it knows of a group when one value of it is set.
	groups := map[string]map[string]string{}
	for name, value := range values {
		dir, file := filepath.Split(name)
		if groups[dir] == nil {
			groups[dir] = map[string]string{}
		}
		groups[dir][file] = value
	}
	for _, dir := range slices.Sorted(maps.Keys(groups)) {
		if unit := filepath.Base(dir); strings.HasSuffix(unit, ".slice") || strings.HasSuffix(unit, ".scope") {
			if err := units.Set(x.ctx, x.r, unit, groups[dir]); err != nil && !x.ended(dir) {
				errs = append(errs, err)
			}
		}
	}
	for _, name := range slices.Sorted(maps.Keys(values)) {
		if err := setValue(x.l.Path("/sys/fs/cgroup/"+name), values[name]); err != nil && !x.ended(name) {
			errs = append(errs, fmt.Errorf("set %s to %q: %w", name, values[name], err))
		}
	}
	return errors.Join(errs...)
}

// ended: the group belongs to a container that is not there any more. Its program came to its end
// after it was restored, as that of a Job does. If it was never restored, the comparison tells.
func (x restorer) ended(name string) bool {
	parts := strings.Split(name, "/")
	i := slices.IndexFunc(parts, func(p string) bool { return strings.HasSuffix(p, ".scope") })
	return i >= 0 && !there(x.l.Path("/sys/fs/cgroup/"+strings.Join(parts[:i+1], "/")))
}

// setValue writes into a file that must be there.
func setValue(file, value string) error {
	data, err := os.ReadFile(file)
	if err != nil {
		return err
	}
	if strings.TrimSpace(string(data)) == value {
		return nil
	}
	f, err := os.OpenFile(file, os.O_WRONLY|os.O_TRUNC, 0)
	if err != nil {
		return err
	}
	_, err = f.WriteString(value)
	return errors.Join(err, f.Close())
}
