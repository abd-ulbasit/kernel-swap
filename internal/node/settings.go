package node

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"strings"
)

// AtLeast reads the start of a kernel release such as "7.2.11-300.fc45.aarch64".
func AtLeast(kernel string, major, minor int) bool {
	var a, b int
	if n, err := fmt.Sscanf(kernel, "%d.%d", &a, &b); n != 2 || err != nil {
		return false
	}
	return a > major || a == major && b >= minor
}

// HostSettings are kernel settings of the whole machine that containers ask for. A container that
// prepares the machine for a database sets one of them, ends, and does not run again after a swap.
// The kubelet sets vm.overcommit_memory: without it, a large program may not fit at the restore.
var HostSettings = []string{
	"vm.max_map_count", "vm.overcommit_memory", "vm.swappiness",
	"fs.file-max", "fs.nr_open", "fs.aio-max-nr",
	"fs.inotify.max_user_watches", "fs.inotify.max_user_instances",
	"net.core.rmem_max", "net.core.wmem_max",
	"/sys/kernel/mm/transparent_hugepage/enabled", "/sys/kernel/mm/transparent_hugepage/defrag", // databases ask for "never"
}

// ReadSetting reads one of HostSettings. ok is false if this kernel does not have it.
func ReadSetting(l Layout, name string) (value string, ok bool, err error) {
	data, err := os.ReadFile(l.settingFile(name))
	if errors.Is(err, fs.ErrNotExist) {
		return "", false, nil
	}
	value = strings.TrimSpace(string(data))
	if strings.HasPrefix(name, "/sys/") { // "always [madvise] never" names the choice in use
		_, value, _ = strings.Cut(value, "[")
		value, _, ok = strings.Cut(value, "]")
		if err == nil && !ok {
			err = fmt.Errorf("%s: no choice in %q", name, data)
		}
	}
	return value, err == nil, err
}

// WriteSetting sets one of HostSettings.
func WriteSetting(l Layout, name, value string) error {
	f, err := os.OpenFile(l.settingFile(name), os.O_WRONLY|os.O_TRUNC, 0)
	if err != nil {
		return err
	}
	_, err = f.WriteString(value)
	return errors.Join(err, f.Close())
}

func (l Layout) settingFile(name string) string {
	if strings.HasPrefix(name, "/") {
		return l.Path(name)
	}
	return l.Path("/proc/sys/" + strings.ReplaceAll(name, ".", "/"))
}
