package nudge

import (
	"context"
	"errors"
	"net/netip"
	"os"
	"slices"
	"strings"
	"testing"

	"github.com/abd-ulbasit/kernel-swap/internal/run"
)

const two = `tcp      6 9 ESTABLISHED src=10.9.0.2 dst=192.168.127.2 sport=41000 dport=31198 src=10.42.0.16 dst=10.42.0.1 sport=1 dport=2 use=1
tcp      6 9 ESTABLISHED src=10.9.0.3 dst=192.168.127.2 sport=41001 dport=31198 src=10.42.0.16 dst=10.42.0.1 sport=1 dport=3 use=1
`

var own = []netip.Addr{netip.MustParseAddr("192.168.127.2")}

type sent struct {
	to     string
	packet string
}

// capture replaces the raw socket and remembers every message.
func capture(t *testing.T, fail error) (log *[]sent, closed *bool) {
	t.Helper()
	real := openSender
	t.Cleanup(func() { openSender = real })
	log, closed = new([]sent), new(bool)
	openSender = func() (func(netip.Addr, []byte) error, func(), error) {
		return func(to netip.Addr, b []byte) error {
			*log = append(*log, sent{to.String(), string(b)})
			return fail
		}, func() { *closed = true }, nil
	}
	return log, closed
}

func saved(t *testing.T, numbers ...uint32) []string {
	t.Helper()
	dir := t.TempDir()
	for i, q := range numbers {
		if err := os.WriteFile(dir+"/tcp-stream-"+string(rune('a'+i))+".img", image(q), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	return []string{dir}
}

func TestSendSendsOnePerRoundClientAndNumber(t *testing.T) {
	log, closed := capture(t, nil)
	f := &run.Fake{}
	f.Answer("conntrack -L", []byte(two), nil)
	n, err := Send(context.Background(), f, own, saved(t, 7, 9))
	if err != nil || n != 2 || !*closed {
		t.Fatal(n, err, *closed)
	}
	count := map[sent]int{}
	for _, s := range *log {
		count[s]++
	}
	var want []sent
	for _, c := range Clients(two, own) {
		for _, q := range []uint32{7, 9} {
			want = append(want, sent{c.Client.Addr().String(), string(Packet(c, q))})
		}
	}
	if len(count) != len(want) || len(*log) != rounds*len(want) {
		t.Fatalf("%d messages, %d different", len(*log), len(count))
	}
	for _, w := range want {
		if count[w] != rounds {
			t.Errorf("to %s: %d times, want %d", w.to, count[w], rounds)
		}
	}
}

func TestSendReportsErrors(t *testing.T) {
	log, _ := capture(t, errors.New("refused"))
	f := &run.Fake{}
	f.Answer("conntrack -L", []byte(two), nil)
	_, err := Send(context.Background(), f, own, saved(t, 7))
	if err == nil || !strings.Contains(err.Error(), "refused") || len(*log) != 2*rounds {
		t.Error(err, len(*log))
	}
}

func TestSendWithNothingToSendOpensNothing(t *testing.T) {
	log, closed := capture(t, nil)
	n, err := Send(context.Background(), &run.Fake{}, own, saved(t, 7))
	if n != 0 || err != nil || *closed || !slices.Equal(*log, nil) {
		t.Error(n, err, *closed, *log)
	}
}
