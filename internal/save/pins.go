package save

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path"
	"strings"

	"github.com/abd-ulbasit/kernel-swap/internal/node"
)

// PinFile holds the threads that may not run on all CPUs of their container: container, number of the
// thread inside the pod, CPUs. A database sets this once at its start, and CRIU does not know of it.
const PinFile = "pins.json"

func (s saver) pins() error {
	out := map[string]map[string]string{}
	for _, t := range targets(s.n) {
		usual, err := s.usualCPUs(t.c.Cgroup)
		if err != nil {
			return err
		}
		threads, err := node.Threads(s.l, t.c.Cgroup)
		if err != nil {
			return fmt.Errorf("threads of pod %s, container %q: %w", t.pod, t.c.Name, err)
		}
		for _, thread := range threads {
			if thread.CPUs == usual {
				continue
			}
			if out[t.c.ID] == nil {
				out[t.c.ID] = map[string]string{}
			}
			out[t.c.ID][thread.InPod] = thread.CPUs
		}
	}
	return s.writeJSON(PinFile, out)
}

// usualCPUs are those the container's group may use. Without limits for CPUs in this group, those of the
// nearest group above count.
func (s saver) usualCPUs(cgroup string) (string, error) {
	for level := cgroup; ; level = path.Dir(level) {
		data, err := os.ReadFile(s.l.Path("/sys/fs/cgroup/" + level + "/cpuset.cpus.effective"))
		if err == nil {
			return strings.TrimSpace(string(data)), nil
		}
		if !errors.Is(err, fs.ErrNotExist) || level == "." || level == "/" {
			return "", err
		}
	}
}
