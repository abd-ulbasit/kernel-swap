// Package nudge tells waiting clients "try again now", right after traffic is let through again.
//
// Why: while a machine is away, a client's TCP doubles its retry time. When the machine is back, the client may stay
// silent for as long again. RFC 6069 gives a way out: an ICMP "host unreachable" that quotes the client's own unanswered
// packet makes it take one doubling back, and send at once if the shorter time is already over. Linux does this.
//
// If this package is wrong, nothing breaks: a client ignores a message that does not quote its own packet exactly.
// It then simply waits longer, so a test has to look at the waiting time, not at errors.
package nudge

import (
	"context"
	"encoding/binary"
	"errors"
	"fmt"
	"net/netip"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"time"

	"github.com/abd-ulbasit/kernel-swap/internal/run"
)

// Client is one connection as the client sees it: Node is the address it connected to, not the pod's.
type Client struct{ Client, Node netip.AddrPort }

// rounds is how often each message is sent. Each one takes back one doubling: 12 doublings of 0.2 s are 13 minutes.
const rounds = 12

// maxPackets keeps k3s from waiting for us: which number belongs to which client is not known here,
// so each client gets all of them, and that grows with the square. It is enough for 129 connections.
const maxPackets = 200_000

// openSender is a variable so that a test can see what is sent.
var openSender = rawSender

// Send nudges every client that came in through one of the node's own addresses.
// images are the folders of CRIU images: they hold the number each client is waiting on.
func Send(ctx context.Context, r run.Runner, own []netip.Addr, images []string) (int, error) {
	seqs, err := Numbers(images)
	if err != nil {
		return 0, err
	}
	table, err := r.Run(ctx, nil, "conntrack", "-L", "-p", "tcp", "--state", "ESTABLISHED")
	if err != nil {
		return 0, fmt.Errorf("list connections to nudge: %w", err)
	}
	clients := Clients(string(table), own)
	if len(clients) == 0 || len(seqs) == 0 {
		return 0, nil
	}
	send, done, err := openSender()
	if err != nil {
		return 0, fmt.Errorf("open a raw socket for the nudge: %w", err)
	}
	defer done()
	if n := len(clients) * len(seqs) * rounds; n > maxPackets {
		return 0, fmt.Errorf("%d clients and %d numbers are too many to nudge: %d packets. They come back a bit later by themselves", len(clients), len(seqs), n)
	}
	var errs []error
	for range rounds {
		for _, c := range clients {
			if err := ctx.Err(); err != nil {
				return 0, errors.Join(append(errs, err)...)
			}
			for _, q := range seqs {
				if err := send(c.Client.Addr(), Packet(c, q)); err != nil {
					errs = append(errs, fmt.Errorf("nudge %s: %w", c.Client, err))
				}
			}
		}
		time.Sleep(10 * time.Millisecond)
	}
	return len(clients), errors.Join(errs...)
}

var entry = regexp.MustCompile(`(?m)^tcp .*?ESTABLISHED src=(\S+) dst=(\S+) sport=(\d+) dport=(\d+) `)

// Clients reads "conntrack -L" and keeps the IPv4 connections from outside to one of our own addresses.
func Clients(table string, own []netip.Addr) []Client {
	var out []Client
	for _, m := range entry.FindAllStringSubmatch(table, -1) {
		from, err1 := netip.ParseAddrPort(m[1] + ":" + m[3])
		to, err2 := netip.ParseAddrPort(m[2] + ":" + m[4])
		if err1 != nil || err2 != nil || !from.Addr().Is4() || !slices.Contains(own, to.Addr()) || slices.Contains(own, from.Addr()) {
			continue
		}
		out = append(out, Client{from, to})
	}
	return out
}

// Numbers collects, from every saved TCP connection, the sequence number the other side is waiting to have confirmed.
func Numbers(folders []string) ([]uint32, error) {
	var out []uint32
	for _, f := range folders {
		files, err := filepath.Glob(filepath.Join(f, "tcp-stream-*.img"))
		if err != nil {
			return nil, fmt.Errorf("look for saved connections in %s: %w", f, err)
		}
		for _, p := range files {
			b, err := os.ReadFile(p)
			if err != nil {
				return nil, fmt.Errorf("read saved connection: %w", err)
			}
			q, err := inqSeq(b)
			if err != nil {
				return nil, fmt.Errorf("read saved connection %s: %w", p, err)
			}
			out = append(out, q)
		}
	}
	slices.Sort(out)
	return slices.Compact(out), nil
}

// inqSeq reads field 2 (inq_seq) of CRIU's tcp_stream_entry: two magic numbers, the length of the entry, then plain protobuf.
func inqSeq(b []byte) (uint32, error) {
	if len(b) < 12 {
		return 0, errors.New("file too short")
	}
	n := binary.LittleEndian.Uint32(b[8:])
	b = b[12:]
	if uint64(n) > uint64(len(b)) {
		return 0, errors.New("entry is cut off")
	}
	for b = b[:n]; len(b) > 0; {
		key, k := binary.Uvarint(b)
		if k <= 0 {
			return 0, errors.New("bad field key")
		}
		b = b[k:]
		var v, size uint64
		switch key & 7 {
		case 0:
			if v, k = binary.Uvarint(b); k <= 0 {
				return 0, errors.New("bad number")
			}
			size = uint64(k)
		case 1:
			size = 8
		case 2:
			l, k := binary.Uvarint(b)
			if k <= 0 || l > uint64(len(b)) {
				return 0, errors.New("bad length")
			}
			size = uint64(k) + l
		case 5:
			size = 4
			if len(b) >= 4 {
				v = uint64(binary.LittleEndian.Uint32(b))
			}
		default:
			return 0, fmt.Errorf("unknown field type %d", key&7)
		}
		if size > uint64(len(b)) {
			return 0, errors.New("field is cut off")
		}
		if key>>3 == 2 && key&7 != 2 {
			return uint32(v), nil
		}
		b = b[size:]
	}
	return 0, errors.New("no inq_seq field")
}

// Packet builds the ICMP message "host unreachable" that quotes the client's own packet, without the outer IP header.
func Packet(c Client, seq uint32) []byte {
	b := make([]byte, 8+20+8)
	b[0], b[1] = 3, 1
	ip := b[8:28]
	ip[0], ip[3], ip[6], ip[8], ip[9] = 0x45, 40, 0x40, 64, 6
	copy(ip[12:], c.Client.Addr().AsSlice())
	copy(ip[16:], c.Node.Addr().AsSlice())
	binary.BigEndian.PutUint16(ip[10:], sum(ip))
	tcp := b[28:]
	binary.BigEndian.PutUint16(tcp, c.Client.Port())
	binary.BigEndian.PutUint16(tcp[2:], c.Node.Port())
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
func (c Client) String() string { return c.Client.String() + ">" + strconv.Itoa(int(c.Node.Port())) }
