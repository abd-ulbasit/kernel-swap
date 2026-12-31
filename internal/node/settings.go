package node

import (
	"errors"
	"io/fs"
	"os"
	"strings"
)

// HostSettings are kernel settings of the whole machine that containers ask for. A container that
// prepares the machine for a database sets one of them, ends, and does not run again after a swap.
// The kubelet sets vm.overcommit_memory: without it, a large program may not fit at the restore.
var HostSettings = []string{
	"vm.max_map_count", "vm.overcommit_memory", "vm.swappiness",
	"fs.file-max", "fs.nr_open", "fs.aio-max-nr",
	"fs.inotify.max_user_watches", "fs.inotify.max_user_instances",
	"net.core.rmem_max", "net.core.wmem_max",
}

// ReadSetting reads one of HostSettings. ok is false if this kernel does not have it.
func ReadSetting(l Layout, name string) (value string, ok bool, err error) {
	data, err := os.ReadFile(l.Path("/proc/sys/" + strings.ReplaceAll(name, ".", "/")))
	if errors.Is(err, fs.ErrNotExist) {
		return "", false, nil
	}
	return strings.TrimSpace(string(data)), err == nil, err
}
