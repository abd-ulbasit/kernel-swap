package save

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"

	"github.com/abd-ulbasit/kernel-swap/internal/node"
)

// ipcOnce keeps the System V shared memory, semaphores and message queues of a pod in the images of
// one of its containers only: the one that is attached to the memory, or else the first.
//
// Why: the containers of a pod share them, so CRIU writes all of them into the images of each
// container, and makes all of them at each restore. At the second one they are there already, and
// CRIU gives up: "Failed to create shm set: File exists". Every Postgres has such a piece of memory,
// so a Postgres with a helper beside it could not come back. CRIU takes a missing file for "none".
// An attached container without them could not come back: "Can't find sysv shmem". restore starts the
// one that has them before the others, see SharedIPC. internal/check refuses a pod with two.
func (s saver) ipcOnce() error {
	for _, p := range s.n.Pods {
		programs := p.Programs()
		if len(programs) < 2 {
			continue
		}
		keeper, err := s.keeper(programs)
		if err != nil {
			return fmt.Errorf("pod %s/%s: %w", p.Namespace, p.Name, err)
		}
		for _, c := range programs {
			if c.ID == keeper {
				continue
			}
			if err := s.dropIPC(c.ID); err != nil {
				return err
			}
		}
	}
	return nil
}

// keeper is asked while all of them are paused, so the answer stays true.
func (s saver) keeper(programs []node.Container) (string, error) {
	var with []node.Container
	for _, c := range programs {
		yes, err := node.HasSharedMemory(s.l, c)
		if err != nil {
			return "", err
		}
		if yes {
			with = append(with, c)
		}
	}
	switch len(with) {
	case 0:
		return programs[0].ID, nil
	case 1:
		return with[0].ID, nil
	}
	return "", fmt.Errorf("containers %s and %s are both attached to System V shared memory, which CRIU cannot bring back", with[0].Name, with[1].Name)
}

// SharedIPC reports whether the saved container has what the containers of its pod share. CRIU
// writes a file only for a kind that is there, so a pod with nothing but a semaphore has one file.
func SharedIPC(dir, id string) bool {
	return slices.ContainsFunc(ipcKinds, func(kind string) bool {
		files, _ := ipcFiles(dir, id, kind) // the pattern is fixed, and only a bad one is an error
		return len(files) > 0
	})
}

// ipcKinds are shared memory, semaphores and message queues.
var ipcKinds = []string{"shm", "sem", "msg"}

func ipcFiles(dir, id, kind string) ([]string, error) {
	return filepath.Glob(filepath.Join(dir, "images", id, "ipcns-"+kind+"-*.img"))
}

func (s saver) dropIPC(id string) error {
	for _, kind := range ipcKinds {
		files, err := ipcFiles(s.dir, id, kind)
		for _, file := range files {
			err = errors.Join(err, os.Remove(file))
		}
		if err != nil {
			return err
		}
	}
	return nil
}
