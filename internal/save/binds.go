package save

import (
	"fmt"
	"os"
	"slices"
	"strings"

	"github.com/abd-ulbasit/kernel-swap/internal/node"
)

// Bind is one bind mount to make again: Source and Target are paths of the node.
type Bind struct {
	Source, Target string
	Dir, ReadOnly  bool
}

type mounted struct {
	dev string
	node.Mount
}

// binds finds now where each bind mount comes from. node.Mount names a place inside a file
// system, and only the device number, which changes at boot, says which file system.
func (s saver) binds() error {
	out, err := Binds(s.l, s.n)
	if err != nil {
		return err
	}
	return s.writeJSON(BindFile, out)
}

// Binds lists the bind mounts of the node with where each one comes from. An error means that one
// of them cannot be made again after a boot.
func Binds(l node.Layout, n node.Node) ([]Bind, error) {
	all, err := readMountinfo(l)
	if err != nil {
		return nil, err
	}
	var out []Bind
	for _, b := range n.Binds {
		source, err := bindSource(all, n, b.Target)
		if err != nil {
			return nil, err
		}
		info, err := os.Stat(l.Path(b.Target))
		if err != nil {
			return nil, err
		}
		out = append(out, Bind{Source: source, Target: b.Target, Dir: info.IsDir(),
			ReadOnly: slices.Contains(strings.Split(b.Options, ","), "ro")})
	}
	return out, nil
}

// BindSource is where the one bind mount at target comes from, for who wants to go on after an error.
func BindSource(l node.Layout, n node.Node, target string) (string, error) {
	all, err := readMountinfo(l)
	if err != nil {
		return "", err
	}
	return bindSource(all, n, target)
}

const kubelet = "/var/lib/kubelet/"

func readMountinfo(l node.Layout) ([]mounted, error) {
	data, err := os.ReadFile(l.Path("/proc/self/mountinfo"))
	if err != nil {
		return nil, err
	}
	var out []mounted
	for _, line := range strings.Split(string(data), "\n") {
		if line == "" {
			continue
		}
		m, err := node.ParseMountinfo([]byte(line))
		if err != nil {
			return nil, err
		}
		out = append(out, mounted{strings.Fields(line)[2], m[0]})
	}
	return out, nil
}

// bindSource looks for the same device mounted elsewhere, in a place that is not itself a bind,
// and takes the one that shows the smallest part that still holds our folder.
func bindSource(all []mounted, n node.Node, target string) (string, error) {
	var bind *mounted
	for i := range all {
		if all[i].Target == target {
			bind = &all[i] // the last one is on top
		}
	}
	if bind == nil {
		return "", fmt.Errorf("bind mount %s is not in mountinfo", target)
	}
	best, source, from := -1, "", ""
	for _, m := range all {
		isBind := slices.ContainsFunc(n.Binds, func(b node.Mount) bool { return b.Target == m.Target })
		rest, inside := strings.CutPrefix(bind.Root+"/", strings.TrimSuffix(m.Root, "/")+"/")
		if m.dev != bind.dev || isBind || !inside || len(m.Root) <= best {
			continue
		}
		best, from, source = len(m.Root), m.Target, strings.TrimSuffix(strings.TrimSuffix(m.Target, "/")+"/"+rest, "/")
	}
	if best < 0 {
		return "", fmt.Errorf("cannot tell where bind mount %s comes from", target)
	}
	// Nobody mounts these after a boot before k3s runs. An empty folder would be there instead.
	ours := slices.ContainsFunc(n.Tmpfs, func(t node.Mount) bool { return t.Target == from })
	if strings.HasPrefix(from+"/", kubelet) && from+"/" != kubelet && !ours {
		return "", fmt.Errorf("the volume %s is on a disk that only k3s mounts, at %s", target, from)
	}
	return source, nil
}
