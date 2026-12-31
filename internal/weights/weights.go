// Package weights puts the CPU weight of every pod slice right before anything is saved.
// Kubernetes leaves them at 100 after a plain reboot (kubernetes issue 144927), and then throws
// pods out at the next k3s start. A swap would carry the wrong values over and hit that.
// If it were wrong, a pod would get too much or too little CPU, or would be thrown out.
package weights

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/abd-ulbasit/kernel-swap/internal/node"
	"github.com/abd-ulbasit/kernel-swap/internal/run"
	"github.com/abd-ulbasit/kernel-swap/internal/units"
)

// Want is the weight of a pod that asks for this much CPU, in thousandths.
// This is the kubelet's formula for pod slices, as a fresh k3s node shows it: 100m give 4.
// runc gives 17 for the same request on container scopes. Only the pod slices are ours to fix.
func Want(milli int64) uint64 {
	shares := uint64(min(max(milli*1024/1000, 2), 262144))
	return 1 + (shares-2)*9999/262142
}

// Fix sets the weight of every pod slice through systemd, also where the file is right already: only
// what systemd knows lasts. It returns one line per file that was wrong. It goes on after an
// error, and returns them all.
func Fix(ctx context.Context, r run.Runner, l node.Layout, n node.Node) ([]string, error) {
	data, err := getPods(ctx, r)
	if err != nil {
		return nil, fmt.Errorf("ask Kubernetes for the CPU requests of the pods: %w", err)
	}
	asked, err := requested(data)
	if err != nil {
		return nil, err
	}
	var changes []string
	var errs []error
	for _, p := range n.Pods {
		line, err := fixPod(ctx, r, l, p, asked)
		if err != nil {
			errs = append(errs, fmt.Errorf("set CPU weight of pod %s/%s: %w", p.Namespace, p.Name, err))
		}
		if line != "" {
			changes = append(changes, line)
		}
	}
	return changes, errors.Join(errs...)
}

// requested is the CPU request of every pod Kubernetes knows, by "<namespace>/<name>". The files of
// the containers do not tell it: an init container that ended counts too, and has none any more.
func requested(data []byte) (map[string]int64, error) {
	list, err := readPods(data)
	if err != nil {
		return nil, err
	}
	out := map[string]int64{}
	for _, p := range list {
		name := p.Metadata.Namespace + "/" + p.Metadata.Name
		if out[name], err = p.asks(); err != nil {
			return nil, fmt.Errorf("CPU request of pod %s: %w", name, err)
		}
	}
	return out, nil
}

func fixPod(ctx context.Context, r run.Runner, l node.Layout, p node.Pod, asked map[string]int64) (string, error) {
	request, ok := asked[p.Namespace+"/"+p.Name]
	if !ok {
		return "", errors.New("Kubernetes does not know this pod")
	}
	slice := ""
	for _, c := range p.Containers {
		if dir := filepath.Dir(c.Cgroup); slice == "" {
			slice = dir
		} else if dir != slice {
			return "", fmt.Errorf("its containers are below %q and %q", slice, dir)
		}
	}
	if !strings.Contains(filepath.Base(slice), "-pod") {
		return "", fmt.Errorf("%q is not a pod slice", slice)
	}
	file := l.Path(filepath.Join("/sys/fs/cgroup", slice, "cpu.weight"))
	data, err := os.ReadFile(file)
	if err != nil {
		return "", err
	}
	old, want := strings.TrimSpace(string(data)), strconv.FormatUint(Want(request), 10)
	if err := units.Set(ctx, r, filepath.Base(slice), map[string]string{"cpu.weight": want}); err != nil {
		return "", err
	}
	if old == want {
		return "", nil
	}
	return fmt.Sprintf("%s/%s: cpu.weight %s -> %s", p.Namespace, p.Name, old, want), nil
}
