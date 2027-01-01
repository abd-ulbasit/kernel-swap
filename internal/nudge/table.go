// Package nudge, part three: who waits. The node knows all connections, and each pod's network knows which ends wait.
package nudge

import (
	"context"
	"errors"
	"fmt"
	"net/netip"
	"regexp"
	"slices"
	"strings"

	"github.com/abd-ulbasit/kernel-swap/internal/run"
)

// Pod is one pod: the name of its network, and its addresses.
type Pod struct {
	NetNS string
	Addrs []netip.Addr
}

// Waiting gives the ends in one pod that tried again at least once and still have no answer, with the addresses as the
// pod knows them. The others must not get a message: an idle connection would keep the error, and a program such as
// nginx asks for it before it uses a kept connection again, and then closes a good one.
func Waiting(ctx context.Context, r run.Runner, netns string) ([]Sender, error) {
	data, err := r.Run(ctx, nil, "nsenter", "--net=/run/netns/"+netns, "ss", "-H", "-t", "-n", "-o", "state", "established")
	if err != nil {
		return nil, fmt.Errorf("ask who waits in %s: %w", netns, err)
	}
	ends, err := parseWaiting(string(data))
	if err != nil {
		return ends, fmt.Errorf("ask who waits in %s: %w", netns, err)
	}
	return ends, nil
}

// waits is a line of "ss" with the timer for trying again, and how often that was done. 0 is a packet that is just on its way.
var waits = regexp.MustCompile(`^\s*\d+\s+\d+\s+(\S+)\s+(\S+)\s.*timer:\(on,[^,)]*,[1-9]\d*\)`)

func parseWaiting(text string) (ends []Sender, err error) {
	for _, line := range strings.Split(text, "\n") {
		m := waits.FindStringSubmatch(line)
		if m == nil {
			continue
		}
		from, err1 := netip.ParseAddrPort(m[1])
		to, err2 := netip.ParseAddrPort(m[2])
		if err1 != nil || err2 != nil {
			err = errors.Join(err, err1, err2)
			continue
		}
		ends = append(ends, Sender{plain(from), plain(to)})
	}
	return ends, err
}

// plain: a program that listens for IPv4 and IPv6 at once has its IPv4 connections as ::ffff:10.42.0.5.
func plain(a netip.AddrPort) netip.AddrPort { return netip.AddrPortFrom(a.Addr().Unmap(), a.Port()) }

// entry is a line of "conntrack -L": the connection as the end that began it sees it, and as the other end sees it.
var entry = regexp.MustCompile(`(?m)^tcp .*?ESTABLISHED` + end + end)

const end = ` src=(\S+) dst=(\S+) sport=(\d+) dport=(\d+)(?: packets=\d+ bytes=\d+)?`

// Senders reads "conntrack -L". outside are the clients that came in through one of our own addresses: whether they wait
// cannot be seen from here. inside are the ends in pods that wait, with the addresses that a router on the way would see.
func Senders(table string, own, pods []netip.Addr, waiting []Sender) (outside, inside []Sender) {
	for _, m := range entry.FindAllStringSubmatch(table, -1) {
		first, err1 := parse(m[1:5])
		second, err2 := parse(m[5:9])
		if err1 != nil || err2 != nil { // also IPv6, which would need brackets
			continue
		}
		if slices.Contains(own, first.To.Addr()) && !slices.Contains(own, first.From.Addr()) && !slices.Contains(pods, first.From.Addr()) {
			outside = append(outside, first)
		}
		if slices.Contains(waiting, first) {
			inside = append(inside, Sender{From: second.To, To: second.From})
		}
		if slices.Contains(waiting, second) {
			inside = append(inside, Sender{From: first.To, To: first.From})
		}
	}
	return outside, inside
}

// parse reads one half of an entry: source, destination and their ports.
func parse(half []string) (Sender, error) {
	from, err1 := netip.ParseAddrPort(half[0] + ":" + half[2])
	to, err2 := netip.ParseAddrPort(half[1] + ":" + half[3])
	return Sender{from, to}, errors.Join(err1, err2)
}
