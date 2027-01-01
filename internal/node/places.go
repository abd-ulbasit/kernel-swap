package node

import (
	"encoding/json"
	"fmt"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"
)

// ConfigMount is one mount that a container was started with. Source is a path of the machine.
type ConfigMount struct {
	Destination, Source string
	Options             []string
}

// ReadOnly reports whether the container cannot write there.
func (m ConfigMount) ReadOnly() bool { return slices.Contains(m.Options, "ro") }

// ConfigMounts lists what the container's config.json says is mounted into it.
func ConfigMounts(c Container) ([]ConfigMount, error) {
	file := filepath.Join(c.Bundle, "config.json")
	data, err := os.ReadFile(file)
	if err != nil {
		return nil, err
	}
	var config struct{ Mounts []ConfigMount }
	if err := json.Unmarshal(data, &config); err != nil {
		return nil, fmt.Errorf("%s: %w", file, err)
	}
	return config.Mounts, nil
}

// RealPath follows links as the mount of a container did. A path that is gone stays as it is.
func RealPath(l Layout, file string) string {
	root, err := filepath.EvalSymlinks(l.Path("/"))
	if err != nil {
		return file
	}
	real, err := filepath.EvalSymlinks(l.Path(file))
	if err != nil {
		return file
	}
	return path.Join("/", strings.TrimPrefix(real, root))
}

// Inside reports whether file is dir or something in it.
func Inside(file, dir string) bool {
	return file == dir || strings.HasPrefix(file, strings.TrimSuffix(dir, "/")+"/")
}

// Under is the mount that a path lies on. Of two at one place the later one is on top.
func Under(all []Mount, file string) Mount {
	var out Mount
	for _, m := range all {
		if Inside(file, m.Target) && len(m.Target) >= len(out.Target) {
			out = m
		}
	}
	return out
}
