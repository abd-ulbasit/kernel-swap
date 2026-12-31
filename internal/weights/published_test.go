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
		"a finished init container does not": {`{"items":[{"metadata":{"namespace":"n","name":"x"},"spec":{"initContainers":[{"resources":{"requests":{"cpu":"2"}}}],"containers":[{"resources":{"requests":{"cpu":"1"}}}]},
"status":{"phase":"Running","resources":{"requests":{"cpu":"3"}}}}]}`, []string{"n/x: asks for 1000m CPU, is counted as 3000m"}},
		"the pod itself asks": {`{"items":[{"metadata":{"namespace":"n","name":"x"},"spec":{"resources":{"requests":{"cpu":"4"}},"containers":[{}]},"status":{"phase":"Running","resources":{"requests":{"cpu":"4"}}}}]}`, nil},
	} {
		got, err := stale([]byte(c.pods))
		if err != nil || !slices.Equal(got, c.want) {
			t.Errorf("%s: got %q, %v, want %q", name, got, err, c.want)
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

func FuzzStale(f *testing.F) {
	f.Add([]byte(list(pod("a", "Running", "100m", "2537m"))))
	f.Fuzz(func(t *testing.T, b []byte) { _, _ = stale(b) }) // must not panic
}
