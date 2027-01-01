package check

import (
	"context"
	"errors"
	"path/filepath"
	"strings"
	"testing"
)

const (
	rules4   = "-j rule show"
	rules6   = "-6 -j rule show"
	routes4  = "-4 -j route show table all"
	routes6  = "-6 -j route show table all"
	fixed    = "-j neigh show nud permanent"
	usual4   = `[{"priority":0,"src":"all","table":"local"},{"priority":32766,"src":"all","table":"main"},{"priority":32767,"src":"all","table":"default"}]`
	usual6   = `[{"priority":0,"src":"all","table":"local"},{"priority":32766,"src":"all","table":"main"}]`
	plain4   = `[{"dst":"default","gateway":"10.42.0.1","dev":"eth0","flags":[]},{"dst":"10.42.0.0/24","dev":"eth0","flags":[]},{"type":"local","dst":"10.42.0.16","dev":"eth0","table":"local","protocol":"kernel","scope":"host"},{"type":"broadcast","dst":"10.42.0.255","dev":"eth0","table":"local","protocol":"kernel","scope":"link"}]`
	plain6   = `[{"dst":"::1","dev":"lo","protocol":"kernel","metric":256},{"dst":"fe80::/64","dev":"eth0","protocol":"kernel"},{"type":"local","dst":"::1","dev":"lo","table":"local","protocol":"kernel"},{"type":"multicast","dst":"ff00::/8","dev":"eth0","table":"local","protocol":"kernel"},{"dst":"ff02::1","dev":"eth0"}]`
	loopback = `{"ifname":"lo","qdisc":"noqueue"}`
)

func (w *world) ip(command string) string {
	p, _ := w.postgres()
	return "ip -n " + filepath.Base(p.NetNS) + " " + command
}

// usualNetwork answers every question about the postgres pod's routing as a real pod would.
func usualNetwork(t *testing.T) *world {
	w := newWorld(t)
	w.write(t, "proc/sys/net/ipv6/conf", "")
	for command, answer := range map[string]string{rules4: usual4, rules6: usual6, routes4: plain4, routes6: plain6, fixed: "[]"} {
		w.f.Answer(w.ip(command), []byte(answer+"\n"), nil)
	}
	return w
}

func TestRoutingThatWouldBeLost(t *testing.T) {
	one := func(command, answer string) func(*world) {
		return func(w *world) { w.f.Answer(w.ip(command), []byte(answer), nil) }
	}
	links := func(lo, eth0 string) func(*world) {
		return one("-j addr show", `[{"ifname":"lo","qdisc":"`+lo+`"},{"ifname":"eth0","qdisc":"`+eth0+`"}]`)
	}
	rule := func(r string) []string {
		return []string{"its network has the routing rule " + r + ", which would be lost"}
	}
	route := func(words ...string) []string {
		return append(words, "its network has the route ", "which would be lost")
	}
	const marked = `{"priority":32766,"src":"all","fwmark":"0x1","table":"main"}`
	for _, c := range []struct {
		name  string
		plant func(*world)
		words []string
	}{
		{"as a pod usually is", func(*world) {}, nil},
		{"ip prints nothing", func(w *world) {
			for _, command := range []string{rules4, rules6, routes4, routes6, fixed} {
				one(command, "")(w)
			}
		}, nil},
		{"fwmark on a usual rule", one(rules4, "["+marked+"]"), rule(marked)},
		{"a rule of its own", one(rules4, `[{"priority":100,"src":"all","table":"main"}]`), rule(`{"priority":100,"src":"all","table":"main"}`)},
		{"another table at a usual place", one(rules4, `[{"priority":0,"src":"all","table":"100"}]`), rule(`{"priority":0,"src":"all","table":"100"}`)},
		{"from one address", one(rules4, `[{"priority":32766,"src":"10.0.0.1","table":"main"}]`), rule(`{"priority":32766,"src":"10.0.0.1","table":"main"}`)},
		{"IPv6 has no default rule", one(rules6, `[{"priority":32767,"src":"all","table":"default"}]`), rule(`{"priority":32767,"src":"all","table":"default"}`)},
		{"a table of its own", one(routes4, `[{"type":"local","dst":"default","dev":"lo","table":"100"}]`), route(`"table":"100"`)},
		{"a range that the pod took for itself", one(routes4, `[{"type":"local","dst":"10.200.0.0/16","dev":"lo","table":"local","scope":"host"}]`), route("10.200.0.0/16")},
		{"an IPv6 range that the pod took for itself", one(routes6, `[{"type":"local","dst":"2001:db8::/64","dev":"lo","table":"local"}]`), route("2001:db8::/64")},
		{"the table default", one(routes4, `[{"dst":"10.0.0.0/8","gateway":"10.42.0.1","dev":"eth0","table":"default"}]`), route(`"table":"default"`)},
		{"the table default, by the kernel", one(routes4, `[{"dst":"10.0.0.0/8","dev":"eth0","table":"default","protocol":"kernel"}]`), route(`"table":"default"`)},
		{"several ways", one(routes4, `[{"dst":"10.9.0.0/16","nexthops":[{"gateway":"10.42.0.1","dev":"eth0","weight":1},{"gateway":"10.42.0.2","dev":"eth0","weight":1}]}]`), route("10.9.0.0/16")},
		{"a way by its number", one(routes4, `[{"dst":"10.9.0.0/16","nhid":7,"gateway":"10.42.0.1","dev":"eth0"}]`), route(`"nhid":7`)},
		{"an IPv6 table of its own", one(routes6, `[{"dst":"fe80::/64","dev":"eth0","table":"7"}]`), route(`"table":"7"`)},
		{"IPv6 default", one(routes6, `[{"dst":"default","gateway":"fe80::1","dev":"eth0"}]`), route(`"dst":"default"`)},
		{"IPv6 gateway to link-local", one(routes6, `[{"dst":"fe80::/64","gateway":"fe80::1","dev":"eth0"}]`), route("fe80::1")},
		{"IPv6 several ways", one(routes6, `[{"dst":"fe80::/64","nexthops":[{"gateway":"fe80::2"}]}]`), route("fe80::2")},
		{"IPv6 global", one(routes6, `[{"dst":"fd42::/64","dev":"eth0"}]`), route("fd42::/64")},
		{"wider than link-local", one(routes6, `[{"dst":"fe80::/9","dev":"eth0"}]`), route("fe80::/9")},
		{"wider than multicast", one(routes6, `[{"dst":"ff00::/7","dev":"eth0"}]`), route("ff00::/7")},
		{"::1 on another interface", one(routes6, `[{"dst":"::1","dev":"eth0"}]`), route(`"::1"`)},
		{"a fixed neighbour", one(fixed, `[{"dst":"10.42.0.9","dev":"eth0","lladdr":"02:00:00:00:00:01","state":["PERMANENT"]}]`), []string{"its network has the fixed neighbour entry ", "10.42.0.9", "which would be lost"}},
		{"a queue on eth0", links("noqueue", "netem"), []string{"its network has the queue setting netem on eth0, which would be lost"}},
		{"a queue on lo", links("htb", "noqueue"), []string{"htb on lo"}},
		{"no queue field", links("", ""), nil},
	} {
		t.Run(c.name, func(t *testing.T) {
			w := usualNetwork(t)
			c.plant(w)
			wantReason(t, w.judge(t), c.words)
		})
	}
}

// A kernel without IPv6 fails the -6 commands.
func TestNoIPv6NoQuestions(t *testing.T) {
	w := newWorld(t)
	w.judge(t)
	for _, call := range w.f.Calls() {
		if strings.Contains(call.Line(), " -6 ") {
			t.Errorf("asked: %s", call.Line())
		}
	}
	if w.asked(w.ip(rules4)) != 1 {
		t.Error("the rules were not asked for")
	}
}

func TestPodsFailsWhenItCannotSeeTheRouting(t *testing.T) {
	for _, command := range []string{rules4, rules6, routes4, routes6, fixed} {
		for name, answer := range map[string]struct {
			out string
			err error
		}{"no ip": {"", errors.New("boom")}, "not JSON": {"{", nil}} {
			w := usualNetwork(t)
			noWait(t, nil)
			w.f.Answer(w.ip(command), []byte(answer.out), answer.err)
			_, err := Pods(context.Background(), w.f, w.l, w.n)
			if err == nil || !strings.Contains(err.Error(), command) {
				t.Errorf("%s, %s: %v", command, name, err)
			}
		}
	}
	w := usualNetwork(t)
	noWait(t, nil)
	w.f.Answer(w.ip(routes6), []byte(`[{"dst":"what"}]`), nil)
	if _, err := Pods(context.Background(), w.f, w.l, w.n); err == nil || !strings.Contains(err.Error(), "what") {
		t.Error(err)
	}
}
