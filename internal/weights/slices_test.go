package weights

import (
	"context"
	"strings"
	"testing"

	"github.com/abd-ulbasit/kernel-swap/internal/run"
)

// The weight is the one of a single pod. Written to another level it would hit other pods too.
func TestFixWritesOnlyTheOnePodSlice(t *testing.T) {
	const burstable = "kubepods.slice/kubepods-burstable.slice"
	for name, c := range map[string]struct{ first, rest, want string }{
		"two pod slices": {burstable + "/a-podx.slice/s.scope", burstable + "/a-pody.slice/c.scope", "containers are below"},
		"a shared slice": {burstable + "/s.scope", burstable + "/c.scope", "not a pod slice"},
	} {
		l, n := realNode(t)
		p := n.Pods[0]
		for i := range p.Containers {
			p.Containers[i].Cgroup = c.rest
		}
		p.Containers[0].Cgroup = c.first
		f := &run.Fake{}
		_, err := fixPod(context.Background(), f, l, p, map[string]int64{p.Namespace + "/" + p.Name: 100})
		if err == nil || !strings.Contains(err.Error(), c.want) || len(f.Calls()) != 0 {
			t.Errorf("%s: %v, ran %v", name, err, f.Calls())
		}
	}
}
