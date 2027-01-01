package nudge

import (
	"encoding/binary"
	"encoding/hex"
	"net/netip"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// The bytes come from lab/guest/nudge.py, whose messages ended the wait of real Linux clients (results/raw/nudge).
func TestPacketIsTheOneThatWorked(t *testing.T) {
	c := Sender{netip.MustParseAddrPort("10.9.0.2:41000"), netip.MustParseAddrPort("192.168.127.2:31198")}
	want := "0301455a0000000045000028000040004006f11a0a090002c0a87f02a02879dedeadbeef"
	if got := hex.EncodeToString(Packet(c, 0xDEADBEEF)); got != want {
		t.Errorf("got  %s\nwant %s", got, want)
	}
}

func TestSendersOutsideAndInPods(t *testing.T) {
	table := `tcp      6 86395 ESTABLISHED src=10.9.0.2 dst=192.168.127.2 sport=41000 dport=31198 src=10.42.0.16 dst=10.42.0.1 sport=9898 dport=31001 [ASSURED] mark=0 use=1
tcp      6 86395 ESTABLISHED src=10.42.0.2 dst=10.43.0.1 sport=33360 dport=443 src=192.168.127.2 dst=10.42.0.2 sport=6443 dport=33360 [ASSURED] mark=0 use=1
tcp      6 86395 ESTABLISHED src=192.168.127.2 dst=192.168.127.2 sport=5000 dport=6443 src=192.168.127.2 dst=192.168.127.2 sport=6443 dport=5000 [ASSURED] mark=0 use=1
tcp      6 20 TIME_WAIT src=10.9.0.3 dst=192.168.127.2 sport=41001 dport=31198 src=10.42.0.16 dst=10.42.0.1 sport=9898 dport=31001 [ASSURED] mark=0 use=1
tcp      6 86395 ESTABLISHED src=10.9.0.4 dst=192.168.127.2 sport=99999 dport=31198 src=10.42.0.16 dst=10.42.0.1 sport=9898 dport=1 mark=0 use=1
tcp      6 86395 ESTABLISHED src=10.42.0.2 dst=10.43.7.7 sport=5001 dport=80 packets=9 bytes=99 src=10.42.0.16 dst=10.42.0.2 sport=9898 dport=5001 packets=8 bytes=88 [ASSURED] mark=0 use=1
tcp      6 86395 ESTABLISHED src=10.42.0.2 dst=8.8.8.8 sport=5002 dport=53 src=8.8.8.8 dst=192.168.127.2 sport=53 dport=6002 [ASSURED] mark=0 use=1
tcp      6 86395 ESTABLISHED src=10.77.0.2 dst=10.77.0.3 sport=5003 dport=53 src=10.77.0.3 dst=10.77.0.2 sport=53 dport=5003 [ASSURED] mark=0 use=1
tcp      6 86395 ESTABLISHED src=10.42.0.2 dst=192.168.127.2 sport=5004 dport=30080 src=10.77.0.3 dst=192.168.127.2 sport=80 dport=6004 [ASSURED] mark=0 use=1
tcp      6 86395 ESTABLISHED src=10.42.0.2 dst=10.43.7.7 sport=5006 dport=80 src=10.42.0.16 dst=10.42.0.2 sport=9898 dport=99999 [ASSURED] mark=0 use=1
tcp      6 86395 ESTABLISHED src=fd00::2 dst=fd00::1 sport=5005 dport=80 src=fd00::1 dst=fd00::2 sport=80 dport=5005 [ASSURED] mark=0 use=1
`
	outside, inside := Senders(table, addrs("192.168.127.2"), addrs("10.42.0.2", "10.42.0.16"))
	if want := senders("10.9.0.2:41000>192.168.127.2:31198", "8.8.8.8:53>192.168.127.2:6002", "10.77.0.3:80>192.168.127.2:6004"); !slices.Equal(outside, want) {
		t.Errorf("outside: got %v, want %v", outside, want)
	}
	// Each as it looks on the way, when the node has changed the addresses. The lines with port 99999 tell too little.
	want := senders("192.168.127.2:31198>10.9.0.2:41000", "10.42.0.2:33360>192.168.127.2:6443",
		"10.42.0.2:5001>10.42.0.16:9898", "10.43.7.7:80>10.42.0.2:5001", "192.168.127.2:6002>8.8.8.8:53", "192.168.127.2:6004>10.77.0.3:80")
	if !slices.Equal(inside, want) {
		t.Errorf("in pods: got %v, want %v", inside, want)
	}
}

// k3s drops a message about a connection that the kernel does not know. Both forms were sent on a real node, and only
// this one reached the two pods (results/raw/odd-pods/icmp-forms.txt).
func TestPodsGetTheFormThatArrived(t *testing.T) {
	table := "tcp      6 86399 ESTABLISHED src=10.42.0.16 dst=10.43.151.114 sport=54906 dport=7400 src=10.42.0.15 dst=10.42.0.16 sport=7400 dport=54906 [ASSURED] mark=0 secctx=system_u:object_r:unlabeled_t:s0 use=1\n"
	_, inside := Senders(table, addrs("192.168.127.2"), addrs("10.42.0.15", "10.42.0.16"))
	if want := senders("10.42.0.16:54906>10.42.0.15:7400", "10.43.151.114:7400>10.42.0.16:54906"); !slices.Equal(inside, want) {
		t.Errorf("got %v, want %v", inside, want)
	}
}

func addrs(list ...string) (out []netip.Addr) {
	for _, a := range list {
		out = append(out, netip.MustParseAddr(a))
	}
	return out
}

func senders(list ...string) (out []Sender) {
	for _, l := range list {
		from, to, _ := strings.Cut(l, ">")
		out = append(out, Sender{netip.MustParseAddrPort(from), netip.MustParseAddrPort(to)})
	}
	return out
}

// image builds a tcp_stream_entry the way CRIU writes it: inq_len 5, inq_seq as given, outq_len 300,
// outq_seq a million after inq_seq, and more fields behind.
func image(seq uint32) []byte {
	e := append([]byte{1<<3 | 0, 5, 2<<3 | 0}, binary.AppendUvarint(nil, uint64(seq))...)
	e = binary.AppendUvarint(append(e, 3<<3|0), 300)
	e = binary.AppendUvarint(append(e, 4<<3|0), uint64(seq+1_000_000))
	e = append(e, 9<<3|2, 2, 'h', 'i')
	b := binary.LittleEndian.AppendUint32([]byte("magicmag"), uint32(len(e)))
	return append(append(b, e...), "queued bytes"...)
}

func TestNumbers(t *testing.T) {
	a, b := t.TempDir(), t.TempDir()
	for p, q := range map[string]uint32{a + "/tcp-stream-1f.img": 4000000000, a + "/tcp-stream-2.img": 7, b + "/tcp-stream-2.img": 7} {
		if err := os.WriteFile(p, image(q), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	theirs, ours, err := Numbers([]string{a, b, filepath.Join(a, "missing")})
	if err != nil || !slices.Equal(theirs, []uint32{7, 4000000000}) || !slices.Equal(ours, []uint32{7 + 999_700, 4000999700}) {
		t.Errorf("got %v, %v, %v", theirs, ours, err)
	}
	if err := os.WriteFile(b+"/tcp-stream-3.img", image(9)[:13], 0o600); err != nil {
		t.Fatal(err)
	}
	if _, _, err := Numbers([]string{b}); err == nil {
		t.Error("a cut file must be an error")
	}
}

// The numbers go round after 4 GiB, and the older CRIU images leave nothing out: a missing field is a broken file.
func TestQueueNumbers(t *testing.T) {
	entry := func(e ...byte) []byte {
		return append(binary.LittleEndian.AppendUint32([]byte("magicmag"), uint32(len(e))), e...)
	}
	in, un, err := queueNumbers(entry(2<<3, 9, 3<<3, 5, 4<<3, 2))
	if err != nil || in != 9 || un != 1<<32-3 {
		t.Errorf("%d, %d, %v", in, un, err)
	}
	for name, e := range map[string][]byte{"no inq_seq": entry(3<<3, 5, 4<<3, 2), "no outq_len": entry(2<<3, 9, 4<<3, 2), "no outq_seq": entry(2<<3, 9, 3<<3, 5), "inq_seq as text": entry(2<<3|2, 0, 3<<3, 5, 4<<3, 2),
		"cut number of four bytes": entry(2<<3, 9, 3<<3, 5, 4<<3, 2, 5<<3|5, 1, 2), "a length that wraps round": entry(append([]byte{2 << 3, 9, 3 << 3, 5, 4 << 3, 2, 9<<3 | 2}, append(binary.AppendUvarint(nil, 1<<64-1), 0, 0, 0, 0, 0, 0, 0, 0)...)...)} {
		if _, _, err := queueNumbers(e); err == nil {
			t.Errorf("%s: no error", name)
		}
	}
}

func FuzzQueueNumbers(f *testing.F) {
	f.Add(image(12345))
	f.Add([]byte{})
	f.Fuzz(func(t *testing.T, b []byte) { _, _, _ = queueNumbers(b) }) // must not panic
}
