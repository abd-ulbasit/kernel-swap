package check

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"syscall"

	"github.com/abd-ulbasit/kernel-swap/internal/firewall"
	"github.com/abd-ulbasit/kernel-swap/internal/node"
	"github.com/abd-ulbasit/kernel-swap/internal/run"
	"github.com/abd-ulbasit/kernel-swap/internal/save"
)

// kernelOptions are what the second kernel needs built in or as modules, to start and to restore.
var kernelOptions = []string{
	"CONFIG_CHECKPOINT_RESTORE", "CONFIG_KEXEC_FILE", "CONFIG_NF_CT_NETLINK", "CONFIG_NF_TABLES",
	"CONFIG_UNIX_DIAG", "CONFIG_INET_DIAG", "CONFIG_PACKET_DIAG", "CONFIG_NETLINK_DIAG", "CONFIG_OVERLAY_FS",
	"CONFIG_TIME_NS", // without it CRIU does not carry the clocks of the programs over, and says nothing
}

// spare is the disk that must stay free beyond what the pods hold.
const spare = 512 << 20

// freeBytes is what can still be written on the disk of dir. Tests replace it.
var freeBytes = func(dir string) (uint64, error) {
	// dir may not be made yet: ask about the closest folder above it that is there.
	for {
		var st syscall.Statfs_t
		err := syscall.Statfs(dir, &st)
		if err == nil {
			return uint64(st.Bavail) * uint64(st.Bsize), nil
		}
		if !errors.Is(err, syscall.ENOENT) || dir == filepath.Dir(dir) {
			return 0, fmt.Errorf("statfs %s: %w", dir, err)
		}
		dir = filepath.Dir(dir)
	}
}

// Machine lists why no swap to kernel can start, with the images in dir. No reasons: it can.
// With kernel "" it looks at everything but the new kernel.
func Machine(ctx context.Context, r run.Runner, l node.Layout, n node.Node, kernel, dir string) []string {
	var out []string
	if kernel != "" {
		out = kernelReasons(l, kernel)
	}
	out = append(out, toolReasons(ctx, r)...)
	out = append(out, hostReasons(l)...)
	out = append(out, firewallReasons(ctx, r)...)
	if _, err := save.Binds(l, n); err != nil {
		out = append(out, err.Error())
	}
	return append(out, diskReasons(l, n, dir)...)
}

func kernelReasons(l node.Layout, kernel string) []string {
	// The name goes into a path, so it must not be able to leave /boot.
	if kernel == "" || strings.Contains(kernel, "/") || strings.Contains(kernel, "..") {
		return []string{fmt.Sprintf("%q is not a kernel release", kernel)}
	}
	var out []string
	if !atLeast(kernel, 5, 14) { // no cgroup.kill, with which a failed restore is taken down
		out = append(out, "kernel "+kernel+" is older than 5.14")
	}
	// The same names boot.Load looks for.
	for _, names := range [][]string{{"vmlinuz-" + kernel}, {"initramfs-" + kernel + ".img", "initrd.img-" + kernel}} {
		if !anyFile(l.Path("/boot"), names) {
			out = append(out, "no file "+strings.Join(names, " or ")+" in /boot")
		}
	}
	data, err := os.ReadFile(l.Path("/boot/config-" + kernel))
	if err != nil {
		return append(out, fmt.Sprintf("cannot read the kernel's config: %v", err))
	}
	have := map[string]bool{}
	for _, line := range strings.Split(string(data), "\n") {
		if name, value, ok := strings.Cut(line, "="); ok && (value == "y" || value == "m") {
			have[name] = true
		}
	}
	for _, o := range kernelOptions {
		if !have[o] {
			out = append(out, "kernel "+kernel+" was built without "+o)
		}
	}
	return out
}

// atLeast reads the start of a release such as "7.2.11-300.fc45.aarch64".
func atLeast(kernel string, major, minor int) bool {
	var a, b int
	if n, err := fmt.Sscanf(kernel, "%d.%d", &a, &b); n != 2 || err != nil {
		return false
	}
	return a > major || a == major && b >= minor
}

func anyFile(dir string, names []string) bool {
	for _, name := range names {
		if info, err := os.Stat(filepath.Join(dir, name)); err == nil && info.Mode().IsRegular() {
			return true
		}
	}
	return false
}

func toolReasons(ctx context.Context, r run.Runner) []string {
	var out []string
	for _, name := range []string{"criu", "conntrack", "nft", "kexec", "tar"} {
		data, err := r.Run(ctx, nil, name, "--version")
		if err != nil {
			out = append(out, fmt.Sprintf("%s not found or does not run: %v", name, err))
			continue
		}
		if name != "criu" {
			continue
		}
		major, minor, ok := criuVersion(string(data))
		if !ok {
			out = append(out, fmt.Sprintf("cannot tell the version of criu from %q", data))
		} else if major < 4 || major == 4 && minor < 3 {
			out = append(out, fmt.Sprintf("criu is %d.%d, it must be 4.3 or newer", major, minor))
		} else if major >= 5 {
			out = append(out, fmt.Sprintf("criu is %d.%d: version 5 and later are not tested", major, minor))
		}
	}
	return out
}

// criuVersion reads the "Version: 4.3" line of "criu --version".
func criuVersion(text string) (major, minor int, ok bool) {
	for _, line := range strings.Split(text, "\n") {
		rest, found := strings.CutPrefix(line, "Version: ")
		if !found {
			continue
		}
		parts := strings.Split(strings.TrimSpace(rest), ".")
		if len(parts) < 2 {
			return 0, 0, false
		}
		major, err1 := strconv.Atoi(parts[0])
		minor, err2 := strconv.Atoi(parts[1])
		return major, minor, err1 == nil && err2 == nil
	}
	return 0, 0, false
}

func hostReasons(l node.Layout) []string {
	var out []string
	enforce, err := os.ReadFile(l.Path("/sys/fs/selinux/enforce"))
	switch {
	case errors.Is(err, fs.ErrNotExist): // no SELinux on this machine
	case err != nil:
		out = append(out, fmt.Sprintf("cannot tell whether SELinux is enforcing: %v", err))
	case strings.TrimSpace(string(enforce)) == "1":
		out = append(out, "SELinux is in enforcing mode")
	}
	if _, err := os.Stat(l.Path("/sys/fs/cgroup/cgroup.controllers")); err != nil {
		out = append(out, fmt.Sprintf("the machine uses cgroup v1, or cgroup v2 cannot be seen: %v", err))
	}
	return out
}

func diskReasons(l node.Layout, n node.Node, dir string) []string {
	need, err := needed(l, n)
	if err != nil {
		return []string{fmt.Sprintf("cannot tell how much disk is needed: %v", err)}
	}
	free, err := freeBytes(dir)
	if err != nil {
		return []string{fmt.Sprintf("cannot tell how much disk is free: %v", err)}
	}
	if free < need {
		return []string{fmt.Sprintf("too little free disk in %s: %d bytes free, %d needed", dir, free, need)}
	}
	return nil
}

// needed is what the processes hold in memory, the files that live in memory, and the spare.
// Memory that processes share is counted for each of them, so the figure errs on the large side.
func needed(l node.Layout, n node.Node) (uint64, error) {
	total := uint64(spare)
	for _, p := range n.Pods {
		for _, c := range p.Containers {
			pids, err := node.CgroupPids(l, c.Cgroup)
			if err != nil {
				return 0, err
			}
			for _, pid := range pids {
				used, err := processMemory(l, pid)
				if err != nil {
					return 0, err
				}
				total += used
			}
			shared, err := sharedMemory(l, c.Cgroup)
			if err != nil {
				return 0, err
			}
			total += shared
		}
	}
	for _, m := range slices.Concat(n.Shm, n.Tmpfs) {
		size, err := fileBytes(l.Path(m.Target))
		if err != nil {
			return 0, err
		}
		total += size
	}
	return total, nil
}

// sharedMemory is counted once per container and not per process: a database with a hundred
// processes has one shared buffer, and CRIU saves it once.
func sharedMemory(l node.Layout, cgroup string) (uint64, error) {
	file := l.Path(filepath.Join("/sys/fs/cgroup", cgroup, "memory.stat"))
	data, err := os.ReadFile(file)
	if err != nil {
		return 0, err
	}
	for _, line := range strings.Split(string(data), "\n") {
		if number, ok := strings.CutPrefix(line, "shmem "); ok {
			return strconv.ParseUint(number, 10, 64)
		}
	}
	return 0, fmt.Errorf("%s: no figure for shmem", file)
}

// processMemory is what a process holds alone: its own memory and what is swapped out.
// A process that ended holds nothing.
func processMemory(l node.Layout, pid int) (uint64, error) {
	status, err := readStatus(l, pid)
	if errors.Is(err, fs.ErrNotExist) || errors.Is(err, syscall.ESRCH) {
		return 0, nil
	}
	if err != nil {
		return 0, err
	}
	if strings.HasPrefix(status["State"], "Z") {
		return 0, nil
	}
	total := uint64(0)
	for _, name := range []string{"RssAnon", "VmSwap"} {
		kb, err := strconv.ParseUint(strings.TrimSuffix(status[name], " kB"), 10, 64)
		if err != nil {
			return 0, fmt.Errorf("process %d: no figure for %s: %w", pid, name, err)
		}
		total += kb << 10
	}
	return total, nil
}

func fileBytes(dir string) (uint64, error) {
	total := uint64(0)
	err := filepath.WalkDir(dir, func(_ string, d fs.DirEntry, err error) error {
		if err != nil || !d.Type().IsRegular() {
			return err
		}
		info, err := d.Info()
		if err == nil {
			total += uint64(info.Size())
		}
		return err
	})
	return total, err
}

func firewallReasons(ctx context.Context, r run.Runner) []string {
	foreign, err := firewall.Foreign(ctx, r, "")
	switch {
	case err != nil:
		return []string{err.Error()}
	case foreign != "":
		return []string{"the host: " + foreign}
	}
	if _, err := firewall.Save(ctx, r, ""); err != nil {
		return []string{err.Error()}
	}
	return nil
}
