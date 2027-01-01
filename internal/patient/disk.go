package patient

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/abd-ulbasit/kernel-swap/internal/node"
)

// answered are the fields of /sys/class/block/<disk>/stat that count what came to an end: reads, writes,
// discards and flushes. Others, like the time with requests under way, also move on a dead disk.
var answered = []int{0, 4, 11, 15}

// Disk finds the disk below a folder. moved gives how many requests it has answered so far.
func Disk(l node.Layout, folder string) (moved func() uint64, err error) {
	files, err := statFiles(l, folder)
	if err != nil {
		return nil, fmt.Errorf("find the disk of %s: %w", folder, err)
	}
	for _, file := range files {
		if _, err := count(file); err != nil {
			return nil, fmt.Errorf("ask the disk of %s what it answered: %w", folder, err)
		}
	}
	return func() (sum uint64) {
		for _, file := range files {
			n, _ := count(file) // a disk that was pulled out counts nothing and never moves again
			sum += n
		}
		return sum
	}, nil
}

func statFiles(l node.Layout, folder string) ([]string, error) {
	data, err := os.ReadFile(l.Path("/proc/self/mountinfo"))
	if err != nil {
		return nil, err
	}
	mounts, err := node.ParseMountinfo(data)
	if err != nil {
		return nil, err
	}
	source := node.Under(mounts, node.RealPath(l, folder)).Source
	if !strings.HasPrefix(source, "/dev/") {
		return nil, fmt.Errorf("%q is not a disk", source)
	}
	disk := filepath.Base(node.RealPath(l, source)) // LVM: /dev/mapper/root leads to /dev/dm-0
	file := func(name string) string { return l.Path(filepath.Join("/sys/class/block", name, "stat")) }
	// btrfs names only one of its disks.
	own, err := filepath.Glob(l.Path(filepath.Join("/sys/fs/btrfs/*/devices", disk)))
	if err != nil || len(own) == 0 {
		return []string{file(disk)}, err
	}
	all, err := filepath.Glob(filepath.Join(filepath.Dir(own[0]), "*"))
	for i := range all {
		all[i] = file(filepath.Base(all[i]))
	}
	return all, err
}

func count(file string) (sum uint64, err error) {
	data, err := os.ReadFile(file)
	if err != nil {
		return 0, err
	}
	fields := strings.Fields(string(data))
	if len(fields) < 11 {
		return 0, errors.New(file + " has too few numbers")
	}
	for _, i := range answered {
		if i >= len(fields) {
			continue // an older kernel does not count discards and flushes
		}
		n, err := strconv.ParseUint(fields[i], 10, 64)
		if err != nil {
			return 0, fmt.Errorf("%s: %w", file, err)
		}
		sum += n
	}
	return sum, nil
}
