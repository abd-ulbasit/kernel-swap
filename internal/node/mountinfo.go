package node

import (
	"fmt"
	"slices"
	"strconv"
	"strings"
)

// ParseMountinfo reads the text of a /proc/<pid>/mountinfo file, in its order.
// Mount IDs and peer groups are left out: they change with every boot.
func ParseMountinfo(data []byte) ([]Mount, error) {
	var mounts []Mount
	for i, line := range strings.Split(string(data), "\n") {
		if line == "" {
			continue
		}
		m, err := parseMount(line)
		if err != nil {
			return nil, fmt.Errorf("line %d: %w", i+1, err)
		}
		mounts = append(mounts, m)
	}
	return mounts, nil
}

// parseMount reads: id parent major:minor root target options [tags...] - type source super-options
func parseMount(line string) (Mount, error) {
	// Split on single spaces: an empty source is an empty field, not a missing one.
	f := strings.Split(line, " ")
	dash := slices.Index(f, "-")
	if dash < 6 || len(f) != dash+4 {
		return Mount{}, fmt.Errorf("not a mountinfo line: %q", line)
	}
	return Mount{
		Root:    unescape(f[3]),
		Target:  unescape(f[4]),
		Options: unescape(joinOptions(f[5], f[dash+3])),
		Type:    unescape(f[dash+1]),
		Source:  unescape(f[dash+2]),
		Device:  f[2],
	}, nil
}

// joinOptions adds the options of the file system to those of this one mount.
// ro and rw come from the mount only: a read-only bind of a writable disk is read-only.
func joinOptions(mount, super string) string {
	all := strings.Split(mount, ",")
	for _, o := range strings.Split(super, ",") {
		if o != "ro" && o != "rw" && !slices.Contains(all, o) {
			all = append(all, o)
		}
	}
	return strings.Join(all, ",")
}

// unescape turns the kernel's \040 and friends (three octal digits) back into bytes.
func unescape(s string) string {
	if !strings.Contains(s, `\`) {
		return s
	}
	var out strings.Builder
	for i := 0; i < len(s); i++ {
		if s[i] == '\\' && i+3 < len(s) {
			if n, err := strconv.ParseUint(s[i+1:i+4], 8, 8); err == nil {
				out.WriteByte(byte(n))
				i += 3
				continue
			}
		}
		out.WriteByte(s[i])
	}
	return out.String()
}
