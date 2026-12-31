package save

import (
	"slices"
	"strings"
	"testing"
)

// The kernel gives these addresses itself. Adding them again after the jump would fail.
func TestOnlyGlobalAddressesAreKept(t *testing.T) {
	var l ipLink
	l.Addrs = slices.Grow(l.Addrs, 3)[:3]
	for i, scope := range []string{"global", "host", "link"} {
		l.Addrs[i].Local, l.Addrs[i].Prefix, l.Addrs[i].Scope = scope, 8, scope
	}
	if got := l.link().Addrs; !slices.Equal(got, []string{"global/8"}) {
		t.Errorf("%q", got)
	}
}

// The restore can only build a pair on cni0 with one bridge. Anything else must stop the swap.
func TestNetworksThatCannotBeRebuiltStopTheSave(t *testing.T) {
	for name, c := range map[string]struct{ command, output, want string }{
		"another bridge": {"ip -j -d link show", strings.ReplaceAll(links, `"master":"cni0"`, `"master":"docker0"`), "cni0"},
		"two interfaces": {"ip -j addr show dev cni0", "[" + strings.Trim(cni0, "[]") + "," + strings.Trim(cni0, "[]") + "]", "not one"},
	} {
		w := newWorld(t)
		w.output[c.command] = c.output
		if err := w.save(Options{}); err == nil || !strings.Contains(err.Error(), c.want) {
			t.Errorf("%s: %v", name, err)
		}
	}
}

// An open connection from outside into a pod is the pod's too, not only the other way round.
func TestConnectionsToAPodAreKept(t *testing.T) {
	const in = "-A -s 192.168.1.9 -d 10.42.0.5 -p tcp --sport 1 --dport 80 --state ESTABLISHED\n"
	got, err := keptEntries(in, []string{"10.42.0.1/24"})
	if err != nil || got != in {
		t.Errorf("%q %v", got, err)
	}
}
