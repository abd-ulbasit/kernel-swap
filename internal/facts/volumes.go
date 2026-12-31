package facts

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	"github.com/abd-ulbasit/kernel-swap/internal/node"
)

// volumes sums every file of the pod's tmpfs volumes: tokens, secrets and memory-backed folders.
// A restore has to fill them again, and an empty one looks like any other mount.
func (t taker) volumes(out Facts, prefix string, p node.Pod) error {
	own := "/var/lib/kubelet/pods/" + p.UID + "/"
	for _, m := range t.n.Tmpfs {
		rest, ok := strings.CutPrefix(m.Target, own)
		if !ok {
			continue
		}
		name := "volume/" + strings.TrimPrefix(rest, "volumes/") + "/"
		if err := t.tree(out, prefix+name, t.l.Path(m.Target)); err != nil {
			return err
		}
	}
	return nil
}

// shm sums every file in the pod's shared memory. A pod that shares the host's IPC has none of its own.
func (t taker) shm(out Facts, prefix, sandbox string) error {
	for _, m := range t.n.Shm {
		if filepath.Base(filepath.Dir(m.Target)) == sandbox {
			return t.tree(out, prefix+"shm/", t.l.Path(m.Target))
		}
	}
	return nil
}

// tree adds one line per file below top. A folder that is not there is an error.
func (t taker) tree(out Facts, prefix, top string) error {
	root, err := os.OpenRoot(top) // nothing in it leads outside of it
	if err != nil {
		return err
	}
	defer root.Close()
	return fs.WalkDir(root.FS(), ".", func(name string, d fs.DirEntry, err error) error {
		if gone(name, err) || err == nil && d.IsDir() {
			return nil
		}
		if err != nil {
			return err
		}
		value, err := sum(root, name, d.Type())
		if gone(name, err) {
			return nil
		}
		if err != nil {
			return err
		}
		return add(out, prefix+name, value)
	})
}

// gone: the pod removed it after it was listed, which it may do. The top folder has to be there.
func gone(name string, err error) bool { return name != "." && errors.Is(err, fs.ErrNotExist) }
