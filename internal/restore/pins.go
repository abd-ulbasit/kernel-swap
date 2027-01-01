package restore

import (
	"fmt"
	"strconv"

	"github.com/abd-ulbasit/kernel-swap/internal/node"
	"github.com/abd-ulbasit/kernel-swap/internal/save"
)

// pins ties threads to their CPUs again, as they were. CRIU does not know of this and says nothing. It is
// done while all are asleep, so none runs on a CPU that it had left to others.
func (x restorer) pins() error {
	var saved map[string]map[string]string
	if err := x.readJSON(save.PinFile, &saved); err != nil {
		return err
	}
	for _, s := range x.kind(false) {
		if err := x.pin(s.c, saved[s.c.ID]); err != nil {
			return fmt.Errorf("pod %s/%s, container %q: %w", s.pod.Namespace, s.pod.Name, s.c.Name, err)
		}
	}
	return nil
}

func (x restorer) pin(c node.Container, saved map[string]string) error {
	if len(saved) == 0 {
		return nil
	}
	threads, err := node.Threads(x.l, c.Cgroup)
	if err != nil {
		return err
	}
	done := 0
	for _, t := range threads {
		cpus, pinned := saved[t.InPod]
		if !pinned {
			continue
		}
		if err := x.command("taskset", "--pid", "--cpu-list", cpus, strconv.Itoa(t.TID)); err != nil {
			return err
		}
		done++
	}
	if done != len(saved) {
		return fmt.Errorf("%d threads were tied to CPUs, and only %d of them are back", len(saved), done)
	}
	return nil
}
