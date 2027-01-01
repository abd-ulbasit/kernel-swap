// Package nudge tells whoever waits for an answer "try again now", right after traffic is let through again.
//
// Why: while a machine is away, a client's TCP doubles its retry time. When the machine is back, the client may stay
// silent for as long again. The same happens to a restored pod that sends while the traffic is still blocked.
// RFC 6069 gives a way out: an ICMP "host unreachable" that quotes the sender's own unanswered packet makes it take
// one doubling back, and send at once if the shorter time is already over. Linux does this.
//
// If this package is wrong, nothing breaks: a sender ignores a message that does not quote its own packet exactly.
// It then simply waits longer, so a test has to look at the waiting time, not at errors.
package nudge

import (
	"context"
	"encoding/binary"
	"errors"
	"fmt"
	"net/netip"
	"regexp"
	"slices"
	"time"

	"github.com/abd-ulbasit/kernel-swap/internal/run"
)

// Sender is one end of a connection that may wait for the other to confirm what it sent. The message goes to From and
// quotes a packet from From to To. For an end outside these are the addresses as that end knows them. For a pod they are
// those after the node has changed them, as for a router on the way: only so does the kernel know which connection is
// meant. It changes them back before the pod gets the message, and k3s's network rules let it through.
type Sender struct{ From, To netip.AddrPort }

// group is senders, and the numbers that each of them may be waiting on.
type group struct {
	senders []Sender
	numbers []uint32
	lost    []lost // for each sender
}

// lost is how many messages to one sender could not be sent, and why the first of them could not.
type lost struct {
	messages int
	why      error
}

// rounds is how often each message is sent. Each one takes back one doubling: 12 doublings of 0.2 s are 13 minutes.
const rounds = 12

// maxPackets keeps k3s from waiting for us: which number belongs to which sender is not known here,
// so each gets all of its group, and that grows with the square. It is enough for 129 connections in each group.
const maxPackets = 200_000

// openSender is a variable so that a test can see what is sent.
var openSender = rawSender

// Send nudges everybody outside who talks to one of the node's own addresses, and every pod that has a connection.
// images are the folders of CRIU images: they hold the numbers that are waited on. It returns how many it nudged.
func Send(ctx context.Context, r run.Runner, own, pods []netip.Addr, images []string) (int, error) {
	theirs, ours, err := Numbers(images)
	if err != nil {
		return 0, err
	}
	table, err := r.Run(ctx, nil, "conntrack", "-L", "-p", "tcp", "--state", "ESTABLISHED")
	if err != nil {
		return 0, fmt.Errorf("list connections to nudge: %w", err)
	}
	outside, inside := Senders(string(table), own, pods)
	groups, err := small(group{senders: outside, numbers: theirs}, group{senders: inside, numbers: ours})
	if len(groups) == 0 {
		return 0, err
	}
	send, done, openErr := openSender()
	if openErr != nil {
		return 0, fmt.Errorf("open a raw socket for the nudge: %w", openErr)
	}
	defer done()
	for range rounds {
		for _, g := range groups {
			if err := g.send(ctx, send); err != nil {
				return 0, err
			}
		}
		time.Sleep(10 * time.Millisecond)
	}
	count := 0
	for _, g := range groups {
		n, lostErr := g.result()
		count, err = count+n, errors.Join(err, lostErr)
	}
	return count, err
}

// small leaves out a group with nobody to nudge, and one that would need too many packets, which is an error.
func small(all ...group) (groups []group, err error) {
	for _, g := range all {
		if n := len(g.senders) * len(g.numbers) * rounds; n > maxPackets {
			err = errors.Join(err, fmt.Errorf("%d connections and %d numbers are too many to nudge: %d packets. They come back a bit later by themselves", len(g.senders), len(g.numbers), n))
		} else if n > 0 {
			g.lost = make([]lost, len(g.senders))
			groups = append(groups, g)
		}
	}
	return groups, err
}

// send sends each message of the group once. One that cannot be sent does not keep the others back.
func (g group) send(ctx context.Context, send func(netip.Addr, []byte) error) error {
	for i, s := range g.senders {
		if err := ctx.Err(); err != nil {
			return err
		}
		for _, q := range g.numbers {
			if err := send(s.From.Addr(), Packet(s, q)); err != nil {
				if g.lost[i].messages++; g.lost[i].why == nil {
					g.lost[i].why = err
				}
			}
		}
	}
	return nil
}

// result counts the senders that got at least one message, and has one error for each that missed some.
func (g group) result() (count int, err error) {
	all := rounds * len(g.numbers)
	for i, l := range g.lost {
		if l.messages < all {
			count++
		}
		if l.messages > 0 {
			err = errors.Join(err, fmt.Errorf("nudge %s: %d of %d messages not sent: %w", g.senders[i].From, l.messages, all, l.why))
		}
	}
	return count, err
}

// entry is a line of "conntrack -L": the connection as the end that began it sees it, and as the other end sees it.
var entry = regexp.MustCompile(`(?m)^tcp .*?ESTABLISHED` + end + end)

const end = ` src=(\S+) dst=(\S+) sport=(\d+) dport=(\d+)(?: packets=\d+ bytes=\d+)?`

// Senders reads "conntrack -L". outside are the IPv4 ends that talk to one of our own addresses, inside those in pods.
func Senders(table string, own, pods []netip.Addr) (outside, inside []Sender) {
	for _, m := range entry.FindAllStringSubmatch(table, -1) {
		first, err1 := parse(m[1:5])
		second, err2 := parse(m[5:9])
		if err1 != nil || err2 != nil { // also IPv6, which would need brackets
			continue
		}
		for _, e := range [][2]Sender{{first, second}, {second, first}} {
			this, other := e[0], e[1]
			switch {
			case slices.Contains(pods, this.From.Addr()):
				inside = append(inside, Sender{From: other.To, To: other.From})
			case slices.Contains(own, this.To.Addr()) && !slices.Contains(own, this.From.Addr()):
				outside = append(outside, this)
			}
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

// Packet builds the ICMP message "host unreachable" that quotes the sender's own packet, without the outer IP header.
func Packet(s Sender, seq uint32) []byte {
	b := make([]byte, 8+20+8)
	b[0], b[1] = 3, 1
	ip := b[8:28]
	ip[0], ip[3], ip[6], ip[8], ip[9] = 0x45, 40, 0x40, 64, 6
	copy(ip[12:], s.From.Addr().AsSlice())
	copy(ip[16:], s.To.Addr().AsSlice())
	binary.BigEndian.PutUint16(ip[10:], sum(ip))
	tcp := b[28:]
	binary.BigEndian.PutUint16(tcp, s.From.Port())
	binary.BigEndian.PutUint16(tcp[2:], s.To.Port())
	binary.BigEndian.PutUint32(tcp[4:], seq)
	binary.BigEndian.PutUint16(b[2:], sum(b))
	return b
}

// sum is the Internet checksum of an even number of bytes.
func sum(b []byte) uint16 {
	var s uint32
	for i := 0; i < len(b); i += 2 {
		s += uint32(binary.BigEndian.Uint16(b[i:]))
	}
	s = s>>16 + s&0xffff
	return ^uint16(s + s>>16)
}

// String helps in logs.
