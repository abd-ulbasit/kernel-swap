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
	"time"

	"github.com/abd-ulbasit/kernel-swap/internal/run"
)

const two = `tcp      6 9 ESTABLISHED src=10.9.0.2 dst=192.168.127.2 sport=41000 dport=31198 src=10.42.0.16 dst=10.42.0.1 sport=1 dport=2 use=1
tcp      6 9 ESTABLISHED src=10.9.0.3 dst=192.168.127.2 sport=41001 dport=31198 src=10.42.0.16 dst=10.42.0.1 sport=1 dport=3 use=1
`

var (
	own  = []netip.Addr{netip.MustParseAddr("192.168.127.2")}
	pods = []Pod{{NetNS: "cni-a", Addrs: []netip.Addr{netip.MustParseAddr("10.42.0.16"), netip.MustParseAddr("10.42.0.17")}}}
)

// waits is what "ss" says in the pod of "two".
const askPod, podWaits = "nsenter --net=/run/netns/cni-a ss", "0 5 10.42.0.16:1 10.42.0.1:2 timer:(on,3sec,2)\n0 5 10.42.0.16:1 10.42.0.1:3 timer:(on,3sec,2)\n"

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
	f.Answer(askPod, []byte(podWaits), nil)
	n, err := Send(context.Background(), f, own, pods, saved(t, 7, 9))
	if err != nil || n != 4 || !*closed {
		t.Fatal(n, err, *closed)
	}
	count := map[sent]int{}
	for _, s := range *log {
		count[s]++
	}
	var want []sent
	outside, inside := Senders(two, own, nil, senders("10.42.0.16:1>10.42.0.1:2", "10.42.0.16:1>10.42.0.1:3"))
	for _, g := range []group{{senders: outside, numbers: []uint32{7, 9}}, {senders: inside, numbers: []uint32{999_707, 999_709}}} {
		for _, s := range g.senders {
			for _, q := range g.numbers {
				want = append(want, sent{s.From.Addr().String(), string(Packet(s, q))})
			}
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
	n, err := Send(context.Background(), f, own, nil, saved(t, 7))
	// One line for each client and not one for each message: the log is for people.
	want := "nudge 10.9.0.2:41000: 12 of 12 messages not sent: refused\nnudge 10.9.0.3:41001: 12 of 12 messages not sent: refused"
	if n != 0 || err == nil || err.Error() != want || len(*log) != 2*rounds {
		t.Errorf("%d nudged, %d messages, %v", n, len(*log), err)
	}
}

// Too many clients outside keep nobody in a pod waiting, and both things are said.
func TestOneGroupTooLargeLeavesTheOther(t *testing.T) {
	f, dirs, sends := many(t, 130)
	table := "tcp      6 9 ESTABLISHED src=10.42.0.16 dst=10.43.0.1 sport=5 dport=443 src=192.168.127.2 dst=10.42.0.16 sport=6443 dport=5 use=1\n"
	real, _ := f.Run(t.Context(), nil, "conntrack", "-L")
	all := &run.Fake{}
	all.Answer("conntrack -L", append([]byte(table), real...), nil)
	all.Answer(askPod, []byte("0 9 10.42.0.16:5 10.43.0.1:443 timer:(on,3sec,2)\n"), nil)
	n, err := Send(t.Context(), all, own, pods, dirs)
	if n != 1 || err == nil || !strings.Contains(err.Error(), "130 connections and 130 numbers are too many") || *sends != 130*rounds {
		t.Errorf("%d nudged, %d packets, %v", n, *sends, err)
	}
}

// Some messages lost is worth a line, but the client did get a nudge.
func TestSendCountsWhoGotOne(t *testing.T) {
	capture(t, nil)
	calls := 0
	openSender = func() (func(netip.Addr, []byte) error, func(), error) {
		return func(netip.Addr, []byte) error {
			if calls++; calls == 1 {
				return errors.New("no buffer")
			}
			return nil
		}, func() {}, nil
	}
	f := &run.Fake{}
	f.Answer("conntrack -L", []byte(two), nil)
	n, err := Send(context.Background(), f, own, nil, saved(t, 7, 9))
	if n != 2 || err == nil || err.Error() != "nudge 10.9.0.2:41000: 1 of 24 messages not sent: no buffer" {
		t.Error(n, err)
	}
}

func TestSendWithNothingToSendOpensNothing(t *testing.T) {
	log, closed := capture(t, nil)
	f := &run.Fake{}
	f.Answer("conntrack -L", []byte(two), nil)
	if n, err := Send(context.Background(), f, own, pods, nil); n != 0 || err != nil || *closed {
		t.Error("no saved connection:", n, err, *closed)
	}
	n, err := Send(context.Background(), &run.Fake{}, own, pods, saved(t, 7))
	if n != 0 || err != nil || *closed || !slices.Equal(*log, nil) {
		t.Error(n, err, *closed, *log)
	}
	// A pod whose ends do not wait, and that talks to the node's own address: nobody gets a message.
	f = &run.Fake{}
	f.Answer("conntrack -L", []byte("tcp      6 9 ESTABLISHED src=10.42.0.17 dst=192.168.127.2 sport=5 dport=10250 src=192.168.127.2 dst=10.42.0.17 sport=10250 dport=5 use=1\n"), nil)
	f.Answer(askPod, []byte("0 0 10.42.0.17:5 192.168.127.2:10250\n"), nil)
	if n, err := Send(context.Background(), f, own, pods, saved(t, 7)); n != 0 || err != nil || len(*log) > 0 {
		t.Error("an idle pod:", n, err, *log)
	}
}

// Each of these keeps somebody waiting, so the log has to say why. None of them keeps the others waiting.
func TestSendSaysWhatWentWrong(t *testing.T) {
	log, _ := capture(t, nil)
	f := &run.Fake{}
	f.Answer("conntrack -L", nil, errors.New("no conntrack"))
	if _, err := Send(t.Context(), f, own, pods, saved(t, 7)); err == nil || !strings.Contains(err.Error(), "no conntrack") {
		t.Error("no table:", err)
	}
	f = &run.Fake{}
	f.Answer("conntrack -L", []byte(two), nil)
	f.Answer(askPod, nil, errors.New("no ss"))
	if n, err := Send(t.Context(), f, own, pods, saved(t, 7)); n != 2 || err == nil || !strings.Contains(err.Error(), "no ss") || len(*log) != 2*rounds {
		t.Error("a pod that does not answer:", n, err, len(*log))
	}
	openSender = func() (func(netip.Addr, []byte) error, func(), error) { return nil, nil, errors.New("not root") }
	if n, err := Send(t.Context(), f, own, nil, saved(t, 7)); n != 0 || err == nil || !strings.Contains(err.Error(), "not root") {
		t.Error("no socket:", n, err)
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
	if n, err := Send(ctx, f, own, nil, dirs); n != 0 || !errors.Is(err, context.Canceled) || *sends > 0 {
		t.Errorf("%d, %v, %d packets after the cancel", n, err, *sends)
	}
	// Half way: the next message is not sent any more, and who got one still counts.
	ctx, cancel = context.WithCancel(t.Context())
	openSender = func() (func(netip.Addr, []byte) error, func(), error) {
		return func(netip.Addr, []byte) error {
			if *sends++; *sends == 23 {
				cancel()
			}
			return nil
		}, func() {}, nil
	}
	if n, err := Send(ctx, f, own, nil, dirs); n != 2 || !errors.Is(err, context.Canceled) || *sends != 23 {
		t.Errorf("%d, %v, %d packets, want 23", n, err, *sends)
	}
}

// k3s waits for us, so there is an end, also when each message takes long.
func TestNudgeHasAnEnd(t *testing.T) {
	f, dirs, sends := many(t, 20)
	real := patience
	t.Cleanup(func() { patience = real })
	patience = 30 * time.Millisecond
	openSender = func() (func(netip.Addr, []byte) error, func(), error) {
		return func(netip.Addr, []byte) error { *sends++; time.Sleep(time.Millisecond); return nil }, func() {}, nil
	}
	if _, err := Send(t.Context(), f, own, nil, dirs); !errors.Is(err, context.DeadlineExceeded) || *sends > 30 {
		t.Errorf("%v, %d packets", err, *sends)
	}
}

// Linux drops a message while a program uses the connection, so the rounds must not come all at once.
func TestNudgeLeavesTimeBetweenRounds(t *testing.T) {
	f, dirs, _ := many(t, 1)
	start := time.Now()
	if _, err := Send(t.Context(), f, own, nil, dirs); err != nil || time.Since(start) < (rounds-1)*pause {
		t.Error(err, time.Since(start))
	}
}

// k3s waits for the nudge, and the packets grow with the square of the connections.
func TestNudgeHasALimit(t *testing.T) {
	f, dirs, sends := many(t, 129)
	if n, err := Send(t.Context(), f, own, nil, dirs); err != nil || n != 129 || *sends != 129*129*rounds {
		t.Errorf("129 connections: %d senders, %v, %d packets", n, err, *sends)
	}
	f, dirs, sends = many(t, 130)
	if _, err := Send(t.Context(), f, own, nil, dirs); err == nil || *sends > 0 || !strings.Contains(err.Error(), "130 connections") {
		t.Errorf("130 connections: %v, %d packets", err, *sends)
	}
}
