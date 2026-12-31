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
		Containers, InitContainers []container
	}
	Status struct {
		Phase     string
		Resources requests
	}
}

// stale lists the pods that Kubernetes counts with more CPU than they ask for.
func stale(pods []byte) ([]string, error) {
	var list struct{ Items []apiPod }
	if err := json.Unmarshal(pods, &list); err != nil {
		return nil, fmt.Errorf("read the list of pods: %w", err)
	}
	var out []string
	for _, p := range list.Items {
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

// asks is the request of the pod itself or the sum of what runs in it. An init container that
// restarts always is a sidecar and runs too.
func (p apiPod) asks() (int64, error) {
	running := p.Spec.Containers
	for _, c := range p.Spec.InitContainers {
		if c.RestartPolicy == "Always" {
			running = append(running, c)
		}
	}
	sum := int64(0)
	for _, c := range running {
		m, err := milli(c.Resources.Requests.CPU)
		if err != nil {
			return 0, err
		}
		sum += m
	}
	own, err := milli(p.Spec.Resources.Requests.CPU)
	return max(own, sum), err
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
		pods, err := r.Run(ctx, nil, "k3s", "kubectl", "get", "pods", "-A", "-o", "json")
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
