package main

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

func TestDiscardPlanAndK3sRan(t *testing.T) {
	m, f := newReal(t)
	put(t, filepath.Join(m.dir, "plan.json"), "x")
	must(t, m.DiscardPlan(false))
	if _, err := os.Stat(filepath.Join(m.dir, "plan.json")); err == nil {
		t.Error("the plan is still there")
	}
	if m.K3sRan() {
		t.Error("no /run/k3s yet")
	}
	must(t, os.MkdirAll(m.l.Path("/run/k3s"), 0o755))
	if !m.K3sRan() {
		t.Error("k3s ran")
	}
	must(t, m.UnloadKernel(context.Background()))
	if got := lines(f); !slices.Equal(got, []string{"kexec -s -u"}) {
		t.Errorf("%q", got)
	}
}

func TestSubcommands(t *testing.T) {
	for _, c := range []struct {
		args []string
		want arguments
	}{
		{[]string{"hold"}, arguments{name: "hold"}},
		{[]string{"hold", "off"}, arguments{name: "hold", off: true}},
		{[]string{"discard"}, arguments{name: "discard"}},
		{[]string{"verify", "--json"}, arguments{name: "verify", json: true}},
	} {
		got, err := parse(c.args)
		if err != nil || got != c.want {
			t.Errorf("%q: %+v %v", c.args, got, err)
		}
	}
	m, f := newReal(t)
	if code := change(context.Background(), m, arguments{name: "hold", off: true}, &bytes.Buffer{}); code != 0 {
		t.Fatal(code)
	}
	if calls := f.Calls(); len(calls) != 1 || strings.Contains(string(calls[0].Stdin), "drop") {
		t.Errorf("hold off: %q", calls)
	}
	f.FailNth(len(f.Calls())+1, boom)
	if code := change(context.Background(), m, arguments{name: "discard"}, &bytes.Buffer{}); code != 0 {
		t.Error("discard must always end with 0, k3s waits for it")
	}
}
