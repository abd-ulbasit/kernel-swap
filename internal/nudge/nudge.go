// Package nudge tells whoever waits for an answer "try again now", right after traffic is let through again.
//
// Why: while a machine is away, a client's TCP doubles its retry time. When the machine is back, the client may stay
// silent for as long again. The same happens to a restored pod that sends while the traffic is still blocked.
// RFC 6069 gives a way out: an ICMP "host unreachable" that quotes the sender's own unanswered packet makes it take
// one doubling back, and send at once if the shorter time is already over. Linux does this.
//
// If this package is wrong, a sender ignores the message, because it does not quote its own packet, and waits longer. So a
// test has to look at the waiting time, not at errors. One thing can go wrong: an idle connection takes the message too,
// and keeps the error until its next answer. In a pod we see who waits, and tell only those. A client outside we cannot see.
package nudge

import (
	"context"
	"encoding/binary"
	"errors"
	"fmt"
	"net/netip"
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
	tried   []tried // for each sender
}

// tried is how many messages to one sender were sent, how many could not be, and why the first of them could not.
type tried struct {
	sent, lost int
	why        error
}

// rounds is how often each message is sent. Each one takes back one doubling: 12 doublings of 0.2 s are 13 minutes.
const rounds = 12

const pause = 10 * time.Millisecond

// maxPackets keeps k3s from waiting for us: which number belongs to which sender is not known here,
// so each gets all of its group, and that grows with the square. It is enough for 129 saved connections that all wait.
const maxPackets = 200_000

// patience is the longest that k3s waits for us.
var patience = 5 * time.Second

// openSender is a variable so that a test can see what is sent.
var openSender = rawSender

// Send nudges every client outside that came in through one of the node's own addresses, and every end in a pod that waits.
// images are the folders of CRIU images: they hold the numbers that are waited on. It returns how many it nudged.
// An error about some of them does not keep the others from being nudged.
func Send(ctx context.Context, r run.Runner, own []netip.Addr, pods []Pod, images []string) (int, error) {
	ctx, cancel := context.WithTimeout(ctx, patience)
	defer cancel()
	theirs, ours, err := Numbers(images)
	if err != nil || len(theirs) == 0 {
		return 0, err
	}
	table, err := r.Run(ctx, nil, "conntrack", "-L", "-p", "tcp", "--state", "ESTABLISHED")
	if err != nil {
		return 0, fmt.Errorf("list connections to nudge: %w", err)
	}
	var addrs []netip.Addr
	var waiting []Sender
	for _, p := range pods {
		ends, askErr := Waiting(ctx, r, p.NetNS)
		addrs, waiting, err = append(addrs, p.Addrs...), append(waiting, ends...), errors.Join(err, askErr)
	}
	outside, inside := Senders(string(table), own, addrs, waiting)
	groups, tooMany := small(group{senders: outside, numbers: theirs}, group{senders: inside, numbers: ours})
	if err = errors.Join(err, tooMany); len(groups) == 0 {
		return 0, err
	}
	count, sendErr := sendAll(ctx, groups)
	return count, errors.Join(err, sendErr)
}

// sendAll sends all rounds. The pause between them is for a sender that is busy with its connection: then Linux drops the message.
func sendAll(ctx context.Context, groups []group) (count int, err error) {
	send, done, err := openSender()
	if err != nil {
		return 0, fmt.Errorf("open a raw socket for the nudge: %w", err)
	}
	defer done()
	for i := 0; i < rounds && ctx.Err() == nil; i++ {
		for _, g := range groups {
			g.send(ctx, send)
		}
		time.Sleep(pause)
	}
	if ctx.Err() != nil {
		err = fmt.Errorf("stopped before all messages were sent: %w", ctx.Err())
	}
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
			g.tried = make([]tried, len(g.senders))
			groups = append(groups, g)
		}
	}
	return groups, err
}

// send sends each message of the group once. One that cannot be sent does not keep the others back.
func (g group) send(ctx context.Context, send func(netip.Addr, []byte) error) {
	for i, s := range g.senders {
		t := &g.tried[i]
		for _, q := range g.numbers {
			if ctx.Err() != nil {
				return
			}
			if err := send(s.From.Addr(), Packet(s, q)); err == nil {
				t.sent++
			} else if t.lost++; t.why == nil {
				t.why = err
			}
		}
	}
}

// result counts the senders that got at least one message, and has one error for each that missed some.
func (g group) result() (count int, err error) {
	for i, t := range g.tried {
		if t.sent > 0 {
			count++
		}
		if t.lost > 0 {
			err = errors.Join(err, fmt.Errorf("nudge %s: %d of %d messages not sent: %w", g.senders[i].From, t.lost, t.sent+t.lost, t.why))
		}
	}
	return count, err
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
