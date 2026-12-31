package weights

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"
	"time"
)

// The numbers are those of a k3s 1.37.4 node: 2537m is what a weight of 100 is published as.
func pod(name, phase, asks, says string) string {
	return `{"metadata":{"namespace":"default","name":"` + name + `"},"spec":{"containers":[{"resources":{"requests":{"cpu":"` + asks + `"}}},{"resources":{}}]},
"status":{"phase":"` + phase + `","resources":{"requests":{"cpu":"` + says + `"}}}}`
}

func list(pods ...string) string { return `{"items":[` + strings.Join(pods, ",") + `]}` }

func TestStale(t *testing.T) {
	for name, c := range map[string]struct {
		pods string
		want []string
	}{
		"right":                           {list(pod("a", "Running", "100m", "79m"), pod("b", "Running", "1m", "2m"), pod("c", "Running", "1", "1"), pod("d", "Running", "0.5", "500m")), nil},
		"weight 100":                      {list(pod("a", "Running", "100m", "79m"), pod("b", "Running", "100m", "2537m")), []string{"default/b: asks for 100m CPU, is counted as 2537m"}},
		"one more than allowed":           {list(pod("a", "Running", "100m", "111m")), []string{"default/a: asks for 100m CPU, is counted as 111m"}},
		"just allowed":                    {list(pod("a", "Running", "100m", "110m")), nil},
		"finished pods count for nothing": {list(pod("a", "Succeeded", "100m", "2537m"), pod("b", "Failed", "100m", "2537m")), nil},
		"a pending pod can be thrown out": {list(pod("a", "Pending", "100m", "2537m")), []string{"default/a: asks for 100m CPU, is counted as 2537m"}},
		"no request, nothing published":   {`{"items":[{"metadata":{"name":"x"},"spec":{"containers":[{}]},"status":{"phase":"Running"}}]}`, nil},
		"a sidecar asks too": {`{"items":[{"metadata":{"namespace":"n","name":"x"},"spec":{"initContainers":[{"restartPolicy":"Always","resources":{"requests":{"cpu":"2"}}}],"containers":[{"resources":{"requests":{"cpu":"1"}}}]},
"status":{"phase":"Running","resources":{"requests":{"cpu":"3"}}}}]}`, nil},
		"a finished init container counts if it is larger": {`{"items":[{"metadata":{"namespace":"n","name":"x"},"spec":{"initContainers":[{"resources":{"requests":{"cpu":"2"}}}],"containers":[{"resources":{"requests":{"cpu":"1"}}}]},
"status":{"phase":"Running","resources":{"requests":{"cpu":"3"}}}}]}`, []string{"n/x: asks for 2000m CPU, is counted as 3000m"}},
		"the pod itself asks": {`{"items":[{"metadata":{"namespace":"n","name":"x"},"spec":{"resources":{"requests":{"cpu":"4"}},"containers":[{}]},"status":{"phase":"Running","resources":{"requests":{"cpu":"4"}}}}]}`, nil},
	} {
		got, err := stale([]byte(c.pods))
		if err != nil || !slices.Equal(got, c.want) {
			t.Errorf("%s: got %q, %v, want %q", name, got, err, c.want)
		}
	}
}

func TestAsksFollowsKubernetes(t *testing.T) {
	c := func(cpu, restart string) container {
		out := container{RestartPolicy: restart}
		out.Resources.Requests.CPU = cpu
		return out
	}
	for name, x := range map[string]struct {
		init, run []container
		own, over string
		want      int64
	}{
		"the sum of the containers":               {nil, []container{c("1", ""), c("500m", "")}, "", "", 1500},
		"a smaller init container":                {[]container{c("1", "")}, []container{c("1500m", "")}, "", "", 1500},
		"a larger one":                            {[]container{c("2", "")}, []container{c("1500m", "")}, "", "", 2000},
		"two of them run one after the other":     {[]container{c("2", ""), c("2", "")}, []container{c("1", "")}, "", "", 2000},
		"with the sidecar that started before it": {[]container{c("1", "Always"), c("2", "")}, []container{c("1", "")}, "", "", 3000},
		"but not with the one that started later": {[]container{c("2", ""), c("1", "Always")}, []container{c("100m", "")}, "", "", 2000},
		"a sidecar that asks for more than all":   {[]container{c("2", "Always")}, []container{c("100m", "")}, "", "", 2100},
		"a sidecar runs on":                       {[]container{c("1", "Always")}, []container{c("1", "")}, "", "", 2000},
		"the pod's own request replaces the rest": {nil, []container{c("2", "")}, "500m", "", 500},
		"the overhead comes on top":               {nil, []container{c("1", "")}, "", "250m", 1250},
		"also on top of the pod's own request":    {nil, nil, "1", "250m", 1250},
		"nobody asks for anything":                {nil, []container{c("", "")}, "", "", 0},
	} {
		p := apiPod{}
		p.Spec.InitContainers, p.Spec.Containers, p.Spec.Resources.Requests.CPU, p.Spec.Overhead.CPU = x.init, x.run, x.own, x.over
		if got, err := p.asks(); err != nil || got != x.want {
			t.Errorf("%s: %d %v, want %d", name, got, err, x.want)
		}
	}
}

func TestStaleRefusesWhatItCannotRead(t *testing.T) {
	for _, in := range []string{"", "{", list(pod("a", "Running", "100m", "2.5k")), list(pod("a", "Running", "many", "1m")), list(pod("a", "Running", "-1", "1m"))} {
		if got, err := stale([]byte(in)); err == nil {
			t.Errorf("%q: got %v and no error", in, got)
		}
	}
}

type answers struct {
	out   []string
	calls int
}

func (a *answers) Run(_ context.Context, _ []byte, name string, args ...string) ([]byte, error) {
	if line := name + " " + strings.Join(args, " "); line != "k3s kubectl get pods -A -o json" {
		return nil, errors.New("unexpected command " + line)
	}
	out := a.out[min(a.calls, len(a.out)-1)]
	a.calls++
	if out == "" {
		return nil, errors.New("the API is not there")
	}
	return []byte(out), nil
}

func TestWaitPublished(t *testing.T) {
	bad, good := list(pod("a", "Running", "100m", "2537m")), list(pod("a", "Running", "100m", "79m"))
	// An error in between is only a look that failed.
	a := &answers{out: []string{bad, "", bad, good}}
	if err := WaitPublished(t.Context(), a, time.Minute, time.Millisecond); err != nil || a.calls != 4 {
		t.Errorf("got %v after %d looks, want no error after 4", err, a.calls)
	}
	for _, out := range []string{bad, ""} {
		err := WaitPublished(t.Context(), &answers{out: []string{out}}, 20*time.Millisecond, time.Millisecond)
		if err == nil || (out == bad && !strings.Contains(err.Error(), "default/a: asks for 100m")) || (out == "" && !strings.Contains(err.Error(), "the API is not there")) {
			t.Errorf("%.20q: got %v", out, err)
		}
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if err := WaitPublished(ctx, &answers{out: []string{bad}}, time.Hour, time.Hour); !errors.Is(err, context.Canceled) {
		t.Errorf("got %v, want the cancel", err)
	}
}

func FuzzRequested(f *testing.F) {
	f.Add([]byte(list(pod("a", "Running", "100m", "2537m"))))
	f.Fuzz(func(t *testing.T, b []byte) {
		got, _ := requested(b)
		for name, milli := range got {
			if w := Want(milli); w < 1 || w > 10000 {
				t.Errorf("%s: %d gives the weight %d", name, milli, w)
			}
		}
	})
}

func FuzzStale(f *testing.F) {
	f.Add([]byte(list(pod("a", "Running", "100m", "2537m"))))
	f.Fuzz(func(t *testing.T, b []byte) { _, _ = stale(b) }) // must not panic
}
