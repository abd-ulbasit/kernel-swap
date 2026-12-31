package nudge

import (
	"context"
	"errors"
	"fmt"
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

// many gives n clients and n numbers, and counts the packets.
func many(t *testing.T, n int) (*run.Fake, []string, *int) {
	t.Helper()
	var table strings.Builder
	var dirs []string
	for i := range n {
		fmt.Fprintf(&table, "tcp      6 9 ESTABLISHED src=10.9.0.2 dst=192.168.127.2 sport=%d dport=31198 src=10.42.0.16 dst=10.42.0.1 sport=1 dport=2 use=1\n", 20000+i)
		dirs = append(dirs, saved(t, uint32(i*1000))...)
	}
	f := &run.Fake{}
	f.Answer("conntrack -L", []byte(table.String()), nil)
	sends := 0
	was := openSender
	t.Cleanup(func() { openSender = was })
	openSender = func() (func(netip.Addr, []byte) error, func(), error) {
		return func(netip.Addr, []byte) error { sends++; return nil }, func() {}, nil
	}
	return f, dirs, &sends
}

func TestNudgeStopsWhenCancelled(t *testing.T) {
	f, dirs, sends := many(t, 20)
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if _, err := Send(ctx, f, own, dirs); !errors.Is(err, context.Canceled) || *sends > 0 {
		t.Errorf("%v, %d packets after the cancel", err, *sends)
	}
}

// k3s waits for the nudge, and the packets grow with the square of the connections.
func TestNudgeHasALimit(t *testing.T) {
	f, dirs, sends := many(t, 129)
	if n, err := Send(t.Context(), f, own, dirs); err != nil || n != 129 || *sends != 129*129*rounds {
		t.Errorf("129 connections: %d clients, %v, %d packets", n, err, *sends)
	}
	f, dirs, sends = many(t, 130)
	if _, err := Send(t.Context(), f, own, dirs); err == nil || *sends > 0 || !strings.Contains(err.Error(), "130 clients") {
		t.Errorf("130 connections: %v, %d packets", err, *sends)
	}
}
