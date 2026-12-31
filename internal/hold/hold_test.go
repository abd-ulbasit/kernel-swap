package hold

import (
	"context"
	"errors"
	"testing"

	"github.com/abd-ulbasit/kernel-swap/internal/run"
)

const golden = `add table inet kernel_swap_hold
delete table inet kernel_swap_hold
table inet kernel_swap_hold {
	chain prerouting {
		type filter hook prerouting priority -400; policy drop;
		iifname "cni0" drop
		iifname "veth_a.1-x" drop
		iifname "lo" accept
		tcp dport 2222 accept
		tcp sport 2222 accept
		udp sport 68 udp dport 67 accept
		udp sport 67 udp dport 68 accept
		udp sport 546 udp dport 547 accept
		udp sport 547 udp dport 546 accept
		icmpv6 type { nd-neighbor-solicit, nd-neighbor-advert, nd-router-solicit, nd-router-advert } accept
	}
	chain postrouting {
		type filter hook postrouting priority 400; policy drop;
		oifname "cni0" drop
		oifname "veth_a.1-x" drop
		oifname "lo" accept
		tcp dport 2222 accept
		tcp sport 2222 accept
		udp sport 68 udp dport 67 accept
		udp sport 67 udp dport 68 accept
		udp sport 546 udp dport 547 accept
		udp sport 547 udp dport 546 accept
		icmpv6 type { nd-neighbor-solicit, nd-neighbor-advert, nd-router-solicit, nd-router-advert } accept
	}
}
`

var links = []string{"cni0", "veth_a.1-x"}

func TestRules(t *testing.T) {
	if got := Rules(2222, links); got != golden {
		t.Fatalf("got:\n%s", got)
	}
}

func oneCall(t *testing.T, f *run.Fake, stdin string) {
	t.Helper()
	calls := f.Calls()
	if len(calls) != 1 || calls[0].Line() != "nft -f -" || string(calls[0].Stdin) != stdin {
		t.Fatalf("calls: %q", calls)
	}
}

func TestOnFeedsRulesToNft(t *testing.T) {
	f := &run.Fake{}
	if err := On(context.Background(), f, 2222, links); err != nil {
		t.Fatal(err)
	}
	oneCall(t, f, golden)
}

// Adding an empty table before deleting it means a missing table is not an error, in one transaction.
func TestOffAddsThenDeletes(t *testing.T) {
	f := &run.Fake{}
	if err := Off(context.Background(), f); err != nil {
		t.Fatal(err)
	}
	oneCall(t, f, "add table inet kernel_swap_hold\ndelete table inet kernel_swap_hold\n")
}

func TestErrorsAreReturned(t *testing.T) {
	boom := errors.New("boom")
	for name, do := range map[string]func(run.Runner) error{
		"on":  func(r run.Runner) error { return On(context.Background(), r, 22, nil) },
		"off": func(r run.Runner) error { return Off(context.Background(), r) },
	} {
		f := &run.Fake{}
		f.FailNth(1, boom)
		if err := do(f); !errors.Is(err, boom) {
			t.Errorf("%s: %v", name, err)
		}
	}
}

func TestPortRange(t *testing.T) {
	for port, ok := range map[int]bool{-1: false, 0: false, 1: true, 65535: true, 65536: false} {
		f := &run.Fake{}
		err := On(context.Background(), f, port, nil)
		if (err == nil) != ok || (len(f.Calls()) == 1) != ok {
			t.Errorf("port %d: err %v, %d calls", port, err, len(f.Calls()))
		}
	}
}

// The names go into the input of nft, so a name must not be able to add a rule of its own.
func TestPodLinkNames(t *testing.T) {
	for name, ok := range map[string]bool{
		"cni0": true, "a": true, "A_b.c-9": true, "123456789012345": true,
		"": false, "1234567890123456": false, "cni 0": false, `cni0" accept`: false,
		"cni0\n": false, "cni*": false, "cni/0": false, "cni0;": false,
	} {
		f := &run.Fake{}
		err := On(context.Background(), f, 22, []string{"cni0", name})
		if (err == nil) != ok || (len(f.Calls()) == 1) != ok {
			t.Errorf("name %q: err %v, %d calls", name, err, len(f.Calls()))
		}
		panicked := func() (p bool) {
			defer func() { p = recover() != nil }()
			Rules(22, []string{name})
			return false
		}()
		if panicked == ok {
			t.Errorf("name %q: Rules panicked: %v", name, panicked)
		}
	}
}
