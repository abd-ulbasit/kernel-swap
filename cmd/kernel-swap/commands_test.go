package main

import (
	"bytes"
	"context"
	"strings"
	"testing"

	"github.com/abd-ulbasit/kernel-swap/internal/facts"
)

func TestVerify(t *testing.T) {
	before := facts.Facts{
		"pod/d/db/container/app/id": "1", "pod/d/db/container/app/process/1": "db",
		"pod/d/db/container/app/process/50": "worker", "pod/d/db/container/app/processes": "3",
		"pod/d/db/container/app/mount/data": "rw", "pod/d/lb/net/firewall/iptables-nft nat/PREROUTING": "rules=1",
		"pod/d/db/net/route/0": "x", "host/firewall/x": "y",
	}
	good := result{Done: true, Outcome: "ok", From: "7.2", To: "7.3", Facts: before}
	check := func(last result, key, value string, asJSON bool) (int, string) {
		f := newFake()
		f.before = facts.Facts{}
		for k, v := range before {
			f.before[k] = v
		}
		if key != "" {
			f.before[key] = value
		}
		f.results = []result{last}
		var out bytes.Buffer
		return verify(context.Background(), f, asJSON, &out), out.String()
	}
	if code, out := check(good, "", "", true); code != 0 || out != `{"result":"ok","changes":[]}`+"\n" {
		t.Errorf("same: %d %q", code, out)
	}
	for _, key := range []string{"pod/d/db/container/app/id", "pod/d/db/container/app/process/1",
		"pod/d/db/container/app/mount/data", "pod/d/lb/net/firewall/iptables-nft nat/PREROUTING"} {
		code, out := check(good, key, "other", true)
		want := `{"result":"differences","changes":[{"key":"` + key + `","before":"` + before[key] + `","after":"other"}]}` + "\n"
		if code != 4 || out != want {
			t.Errorf("%s: %d %q", key, code, out)
		}
	}
	// These change by themselves.
	for _, key := range []string{"pod/d/db/container/app/process/50", "pod/d/db/container/app/processes",
		"pod/d/db/net/route/0", "host/firewall/x"} {
		if code, out := check(good, key, "other", true); code != 0 {
			t.Errorf("%s: %d %q", key, code, out)
		}
		if _, out := check(good, key, "other", false); !strings.Contains(out, key) {
			t.Errorf("%s is not shown: %q", key, out)
		}
	}
	notDone := good
	notDone.Done, notDone.Outcome = false, "failed"
	for _, asJSON := range []bool{false, true} {
		if code, out := check(notDone, "", "", asJSON); code != 1 || !strings.Contains(out, "failed") || strings.Count(out, "\n") != 1 {
			t.Errorf("not done: %d %q", code, out)
		}
	}
	var out bytes.Buffer
	if code := verify(context.Background(), newFake(), true, &out); code != 1 || !strings.Contains(out.String(), `"changes":[]`) {
		t.Errorf("no result: %d %q", code, &out)
	}
}

// A person must see at once whether it is well. Hundreds of lines about firewall rules hid it.
func TestVerifyForAPerson(t *testing.T) {
	f := newFake()
	f.results = []result{{Done: true, Outcome: "ok", Facts: facts.Facts{"pod/d/db/container/app/id": "1"}}}
	f.before = facts.Facts{"pod/d/db/container/app/id": "1", "pod/d/db/tcp/a": "x", "pod/d/db/tcp/b": "x", "pod/d/web/tcp/a": "x"}
	for _, rule := range []string{"1", "2", "3"} {
		f.before["host/firewall/iptables-nft filter/A "+rule] = "there"
	}
	var out bytes.Buffer
	code := verify(t.Context(), f, false, &out)
	want := `the last swap ended well, and the pods it brought back are still the same
changed since then, as on every node that runs:
host/firewall: 3 changes
pod/d/db/tcp/a: (missing) -> x
pod/d/db/tcp/b: (missing) -> x
pod/d/web/tcp/a: (missing) -> x
`
	if code != 0 || out.String() != want {
		t.Errorf("%d %q", code, &out)
	}
	if !f.has("ReadRestored") || f.has("ReadNode") { // a Job may have ended since, and that is no reason to say nothing
		t.Error("it reads the strict way")
	}
	f.before = facts.Facts{"pod/d/db/container/app/id": "2"}
	out.Reset()
	if code := verify(t.Context(), f, false, &out); code != 4 || out.String() != "the last swap ended well, and now these pods are not the same any more:\npod/d/db/container/app/id: 1 -> 2\n" {
		t.Errorf("%d %q", code, &out)
	}
	f.results[0].Outcome = "ok, but 1 of the programs ended right after the restore"
	out.Reset()
	if verify(t.Context(), f, false, &out); !strings.Contains(out.String(), "ended ok, but 1 of the programs ended") {
		t.Errorf("it does not say that a program ended: %q", &out)
	}
}

func TestStatus(t *testing.T) {
	var out bytes.Buffer
	m, _ := newReal(t)
	m.Log("restore, containers")
	must(t, m.Record(result{Outcome: "ok", From: "7.2", To: "7.3"}))
	out.Reset()
	if code := status(m, &out); code != 0 || !strings.Contains(out.String(), "7.2 -> 7.3: ok") || !strings.Contains(out.String(), "restore, containers") {
		t.Errorf("status %d %q", code, &out)
	}
}

func TestCheckCommand(t *testing.T) {
	f := newFake()
	var out bytes.Buffer
	if code := checkPods(context.Background(), f, "", &out); code != 0 || out.String() != "default/db-0: will survive\nthe new kernel was not looked at: name it with --to\n" {
		t.Errorf("%d %q", code, &out)
	}
	untouched(t, f, "check")
	for _, kernel := range []string{"7.3", ""} { // a machine that cannot swap says so in both cases
		f = newFake()
		f.reasons = []string{"no criu"}
		out.Reset()
		if code := checkPods(context.Background(), f, kernel, &out); code != 3 || !strings.Contains(out.String(), "because no criu\n") ||
			strings.Contains(out.String(), "--to") != (kernel == "") {
			t.Errorf("%q: %d %q", kernel, code, &out)
		}
	}
}

func TestOnlyOneAtATime(t *testing.T) {
	m, _ := newReal(t)
	unlock, err := m.lock()
	must(t, err)
	if _, err := m.lock(); err == nil {
		t.Error("two at once")
	}
	unlock()
	unlock, err = m.lock()
	must(t, err)
	unlock()
}

func TestUsage(t *testing.T) {
	for _, args := range [][]string{nil, {"nothing"}, {"swap"}, {"swap", "--to", "x", "extra"}} {
		var out bytes.Buffer
		if code := command(context.Background(), args, &out); code != 2 {
			t.Errorf("%q: %d %q", args, code, &out)
		}
	}
}
