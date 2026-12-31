package weights

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"strconv"
	"strings"
	"time"

	"github.com/abd-ulbasit/kernel-swap/internal/run"
)

// tolerance is how much more than its request a pod may be counted as, in thousandths of a CPU.
// A healthy pod is counted as less: 79 for a request of 100.
const tolerance = 10

type requests struct {
	Requests struct{ CPU string }
}

type container struct {
	RestartPolicy string
	Resources     requests
}

type apiPod struct {
	Metadata struct{ Namespace, Name string }
	Spec     struct {
		Resources                  requests
		Overhead                   struct{ CPU string }
		Containers, InitContainers []container
	}
	Status struct {
		Phase     string
		Resources requests
	}
}

func getPods(ctx context.Context, r run.Runner) ([]byte, error) {
	return r.Run(ctx, nil, "k3s", "kubectl", "get", "pods", "-A", "-o", "json")
}

func readPods(data []byte) ([]apiPod, error) {
	var list struct{ Items []apiPod }
	if err := json.Unmarshal(data, &list); err != nil {
		return nil, fmt.Errorf("read the list of pods: %w", err)
	}
	return list.Items, nil
}

// stale lists the pods that Kubernetes counts with more CPU than they ask for.
func stale(pods []byte) ([]string, error) {
	list, err := readPods(pods)
	if err != nil {
		return nil, err
	}
	var out []string
	for _, p := range list {
		if p.Status.Phase == "Succeeded" || p.Status.Phase == "Failed" {
			continue
		}
		name := p.Metadata.Namespace + "/" + p.Metadata.Name
		asks, err := p.asks()
		if err != nil {
			return nil, fmt.Errorf("CPU request of pod %s: %w", name, err)
		}
		counted, err := milli(p.Status.Resources.Requests.CPU)
		if err != nil {
			return nil, fmt.Errorf("published CPU of pod %s: %w", name, err)
		}
		if counted > asks+tolerance {
			out = append(out, fmt.Sprintf("%s: asks for %dm CPU, is counted as %dm", name, asks, counted))
		}
	}
	return out, nil
}

// asks is how much CPU the pod asks for, in thousandths, by the rule of Kubernetes: the sum of what
// runs, or what one init container needs beside the sidecars before it, if that is more. A request
// of the pod as a whole replaces both. The overhead of its runtime comes on top.
// https://github.com/kubernetes/component-helpers/blob/v0.35.0/resource/helpers.go (PodRequests)
func (p apiPod) asks() (int64, error) {
	var errs []error
	read := func(s string) int64 {
		m, err := milli(s)
		errs = append(errs, err)
		return m
	}
	running, sidecars, start := int64(0), int64(0), int64(0)
	for _, c := range p.Spec.Containers {
		running += read(c.Resources.Requests.CPU)
	}
	for _, c := range p.Spec.InitContainers {
		m := read(c.Resources.Requests.CPU)
		if c.RestartPolicy == "Always" { // a sidecar: it goes on running
			running, sidecars, m = running+m, sidecars+m, 0
		}
		start = max(start, sidecars+m)
	}
	total := max(running, start)
	if own := p.Spec.Resources.Requests.CPU; own != "" {
		total = read(own)
	}
	total += read(p.Spec.Overhead.CPU)
	return total, errors.Join(errs...)
}

// milli reads an amount of CPU as Kubernetes writes it: "100m", "2" or "0.5".
func milli(s string) (int64, error) {
	if s == "" {
		return 0, nil
	}
	number, factor := s, 1000.0
	if n, ok := strings.CutSuffix(s, "m"); ok {
		number, factor = n, 1
	}
	v, err := strconv.ParseFloat(number, 64)
	if err != nil || !(v >= 0 && v < 1e9) {
		return 0, fmt.Errorf("%q is not an amount of CPU", s)
	}
	return int64(math.Ceil(v * factor)), nil
}

// WaitPublished returns when Kubernetes counts every pod right, looking again after each pause.
//
// Why: the kubelet publishes the weight of a pod in the pod's status, and at its next start it
// decides by that number who fits on the node. After Fix the number stays wrong for a minute or
// so. Stopping k3s in that time throws pods out, also when the swap itself is taken back.
func WaitPublished(ctx context.Context, r run.Runner, limit, pause time.Duration) error {
	ctx, cancel := context.WithTimeoutCause(ctx, limit, fmt.Errorf("not right after %v", limit))
	defer cancel()
	for {
		pods, err := getPods(ctx, r)
		var wrong []string
		if err == nil {
			wrong, err = stale(pods)
		}
		if err == nil && len(wrong) == 0 {
			return nil
		}
		select {
		case <-ctx.Done():
			return fmt.Errorf("wait until Kubernetes counts the CPU of the pods right: %w", errors.Join(context.Cause(ctx), err, asError(wrong)))
		case <-time.After(pause):
		}
	}
}

func asError(lines []string) error {
	if len(lines) == 0 {
		return nil
	}
	return errors.New(strings.Join(lines, "; "))
}
