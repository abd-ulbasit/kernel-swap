package weights

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/abd-ulbasit/kernel-swap/internal/node"
)

func TestWant(t *testing.T) {
	for milli, want := range map[int64]uint64{
		0: 1, 1: 1, 100: 4, 200: 8, 1000: 39, 4000: 157, // as the fixture's kubelet wrote them
		256000: 10000, 1 << 40: 10000, -5: 1,
	} {
		if got := Want(milli); got != want {
			t.Errorf("Want(%d) = %d, want %d", milli, got, want)
		}
	}
}

// realNode is a copy of the fixtures of a fresh node, where the kubelet's weights are right.
func realNode(t *testing.T) (node.Layout, node.Node) {
	t.Helper()
	root := t.TempDir()
	if err := os.CopyFS(root, os.DirFS("../node/testdata/tree")); err != nil {
		t.Fatal(err)
	}
	l := node.Layout{Root: root}
	n, err := node.Read(l)
	if err != nil {
		t.Fatal(err)
	}
	return l, n
}

func slice(l node.Layout, p node.Pod) string {
	return l.Path(filepath.Join("/sys/fs/cgroup", filepath.Dir(p.Containers[0].Cgroup), "cpu.weight"))
}

// systemd stands in for systemctl: it finds the slice and writes the file, as the real one does.
type systemd struct{ l node.Layout }

func (s systemd) Run(_ context.Context, _ []byte, name string, args ...string) ([]byte, error) {
	if name == "k3s" {
		return api(s.l)
	}
	unit, value := args[len(args)-2], strings.TrimPrefix(args[len(args)-1], "CPUWeight=")
	if want := "systemctl set-property --runtime -- " + unit + " CPUWeight=" + value; name+" "+strings.Join(args, " ") != want {
		return nil, fmt.Errorf("unexpected %s %q", name, args)
	}
	found, _ := filepath.Glob(s.l.Path("/sys/fs/cgroup/kubepods.slice/*/" + unit + "/cpu.weight"))
	alone, _ := filepath.Glob(s.l.Path("/sys/fs/cgroup/kubepods.slice/" + unit + "/cpu.weight"))
	if found = append(found, alone...); len(found) != 1 {
		return nil, fmt.Errorf("%d slices are called %s", len(found), unit)
	}
	return nil, os.WriteFile(found[0], []byte(value), 0o644)
}

// systemd may not know a weight although the file is right, and then puts 100 back at its next reload.
func TestFixTellsSystemdEveryWeight(t *testing.T) {
	l, n := realNode(t)
	c := &counter{next: systemd{l}}
	if _, err := Fix(t.Context(), c, l, n); err != nil || c.calls != len(n.Pods)+1 {
		t.Errorf("%v, %d calls for %d pods", err, c.calls, len(n.Pods))
	}
}

// api is what Kubernetes says about the pods of the fixture. The CPU shares in the files of the
// containers are their requests, 1024 for one CPU.
func api(l node.Layout) ([]byte, error) {
	n, err := node.Read(l)
	if err != nil {
		return nil, err
	}
	var items []string
	for _, p := range n.Pods {
		var containers []string
		for _, c := range p.Containers[1:] {
			data, err := os.ReadFile(filepath.Join(c.Bundle, "config.json"))
			if err != nil {
				return nil, err
			}
			var spec struct {
				Linux struct {
					Resources struct{ CPU struct{ Shares int64 } }
				}
			}
			if err := json.Unmarshal(data, &spec); err != nil {
				return nil, err
			}
			milli := int64(0)
			if s := spec.Linux.Resources.CPU.Shares; s > 2 {
				milli = (s*1000 + 1023) / 1024
			}
			containers = append(containers, fmt.Sprintf(`{"resources":{"requests":{"cpu":"%dm"}}}`, milli))
		}
		items = append(items, fmt.Sprintf(`{"metadata":{"namespace":%q,"name":%q},"spec":{"containers":[%s]},"status":{"phase":"Running"}}`,
			p.Namespace, p.Name, strings.Join(containers, ",")))
	}
	return []byte(list(items...)), nil
}

// asks changes what Kubernetes answers.
type asks struct {
	next systemd
	pods string
	err  error
}

func (a asks) Run(ctx context.Context, in []byte, name string, args ...string) ([]byte, error) {
	if name == "k3s" {
		return []byte(a.pods), a.err
	}
	return a.next.Run(ctx, in, name, args...)
}

// An init container that ended asked for 1 CPU, so the kubelet gave the pod a weight of 39. The
// files of the pod's containers do not show why.
func TestFixDoesNotLowerARightWeight(t *testing.T) {
	l, n := realNode(t)
	n.Pods = n.Pods[:1]
	p := n.Pods[0]
	os.WriteFile(slice(l, p), []byte("39\n"), 0o644)
	pods := list(`{"metadata":{"namespace":"` + p.Namespace + `","name":"` + p.Name + `"},"spec":{
"initContainers":[{"resources":{"requests":{"cpu":"1"}}}],"containers":[{"resources":{"requests":{"cpu":"100m"}}}]}}`)
	if changes, err := Fix(t.Context(), asks{next: systemd{l}, pods: pods}, l, n); err != nil || len(changes) > 0 {
		t.Errorf("%q %v", changes, err)
	}
}

func TestFixNeedsTheAnswerOfKubernetes(t *testing.T) {
	l, n := realNode(t)
	for name, a := range map[string]asks{
		"no answer":       {err: errors.New("the API is not there")},
		"not a list":      {pods: "{"},
		"not an amount":   {pods: list(pod("a", "Running", "many", "1m"))},
		"it knows no pod": {pods: list()},
	} {
		a.next = systemd{l}
		if changes, err := Fix(t.Context(), a, l, n); err == nil || len(changes) > 0 {
			t.Errorf("%s: %q %v", name, changes, err)
		}
	}
}

type counter struct {
	next  systemd
	calls int
}

func (c *counter) Run(ctx context.Context, in []byte, name string, args ...string) ([]byte, error) {
	c.calls++
	return c.next.Run(ctx, in, name, args...)
}

func TestFreshNodeNeedsNoChange(t *testing.T) {
	l, n := realNode(t)
	changes, err := Fix(t.Context(), systemd{l}, l, n)
	if err != nil || len(changes) != 0 || len(n.Pods) != 8 {
		t.Fatalf("%v %v, %d pods", changes, err, len(n.Pods))
	}
}

func TestFixWritesOnlyWhatDiffers(t *testing.T) {
	l, n := realNode(t)
	var want []string
	for _, p := range n.Pods {
		data, err := os.ReadFile(slice(l, p))
		if err != nil {
			t.Fatal(err)
		}
		want = append(want, strings.TrimSpace(string(data)))
		os.WriteFile(slice(l, p), []byte("100\n"), 0o644)
	}
	changes, err := Fix(t.Context(), systemd{l}, l, n)
	if err != nil {
		t.Fatal(err)
	}
	differ := 0
	for i, p := range n.Pods {
		data, _ := os.ReadFile(slice(l, p))
		if got := strings.TrimSpace(string(data)); got != want[i] {
			t.Errorf("%s: %s, want %s", p.Name, got, want[i])
		}
		if want[i] != "100" {
			differ++
			if !strings.Contains(strings.Join(changes, "\n"), p.Name+": cpu.weight 100 -> "+want[i]) {
				t.Errorf("no line for %s: %q", p.Name, changes)
			}
		}
	}
	if len(changes) != differ || differ == 0 {
		t.Fatalf("%d lines, %d differ", len(changes), differ)
	}
}

func TestFixGoesOnAndReportsErrors(t *testing.T) {
	l, n := realNode(t)
	os.Remove(slice(l, n.Pods[0]))
	os.WriteFile(slice(l, n.Pods[1]), []byte("100\n"), 0o644)
	os.WriteFile(slice(l, n.Pods[2]), []byte("100\n"), 0o644)
	n.Pods[3].Name += "-unknown"
	changes, err := Fix(t.Context(), systemd{l}, l, n)
	if err == nil || !strings.Contains(err.Error(), n.Pods[0].Name) || !strings.Contains(err.Error(), n.Pods[3].Name) {
		t.Fatalf("errors: %v", err)
	}
	if len(changes) == 0 {
		t.Fatal("stopped at the first error")
	}
}

// A container that is not below a pod slice must never make us write a shared level.
func TestFixRefusesSharedLevel(t *testing.T) {
	l, n := realNode(t)
	n.Pods[0].Containers[0].Cgroup = "kubepods.slice/x.scope"
	if _, err := Fix(t.Context(), systemd{l}, l, n); err == nil {
		t.Fatal("no error")
	}
}
