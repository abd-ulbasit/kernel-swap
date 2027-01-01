package nudge

import (
	"encoding/binary"
	"encoding/hex"
	"errors"
	"net/netip"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/abd-ulbasit/kernel-swap/internal/run"
)

const ssText = `0      80                 10.42.0.6:7400                10.42.0.5:45108 timer:(on,2.769sec,1)
0      0      127.0.0.1:58138 127.0.0.1:7300                         
0      52     127.0.0.1:7300  127.0.0.1:58142 timer:(on,218ms,0)     
0      0      127.0.0.1:58142 127.0.0.1:7300 timer:(unknown,037ms,0)
0      0               10.42.0.35:55516          10.43.0.1:443 timer:(keepalive,20sec,0)
0      30                 10.42.0.6:7400                10.42.0.9:45112 timer:(persist,1.2sec,3)
0      34     [::ffff:10.42.0.244]:8000     [::ffff:10.42.0.240]:46102 timer:(on,1min12sec,11)
`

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
	// The ends as their pods know them. The pod of port 5004 goes through the node's own address and is no client outside.
	// The servers at the other end of 5002 and 5004 are none either: they did not come in here.
	waiting := senders("10.42.0.16:9898>10.42.0.1:31001", "10.42.0.2:33360>10.43.0.1:443", "10.42.0.2:5001>10.43.7.7:80", "10.42.0.16:9898>10.42.0.2:5001",
		"10.42.0.2:5002>8.8.8.8:53", "10.42.0.2:5004>192.168.127.2:30080", "10.42.0.2:5006>10.43.7.7:80", "10.42.0.2:5>10.42.0.16:6")
	outside, inside := Senders(table, addrs("192.168.127.2"), addrs("10.42.0.2", "10.42.0.16"), waiting)
	if want := senders("10.9.0.2:41000>192.168.127.2:31198"); !slices.Equal(outside, want) {
		t.Errorf("outside: got %v, want %v", outside, want)
	}
	// Each as it looks on the way, when the node has changed the addresses. The lines with port 99999 tell too little.
	want := senders("192.168.127.2:31198>10.9.0.2:41000", "10.42.0.2:33360>192.168.127.2:6443",
		"10.42.0.2:5001>10.42.0.16:9898", "10.43.7.7:80>10.42.0.2:5001", "192.168.127.2:6002>8.8.8.8:53", "192.168.127.2:6004>10.77.0.3:80")
	if !slices.Equal(inside, want) {
		t.Errorf("in pods: got %v, want %v", inside, want)
	}
	// Only the ends that wait: of the two ends of one connection maybe one, or none.
	if _, inside := Senders(table, addrs("192.168.127.2"), nil, senders("10.42.0.16:9898>10.42.0.2:5001")); !slices.Equal(inside, senders("10.43.7.7:80>10.42.0.2:5001")) {
		t.Errorf("one end waits: %v", inside)
	}
}

// k3s drops a message about a connection that the kernel does not know. Both forms were sent on a real node, and only
// this one reached the two pods (results/raw/odd-pods/icmp-forms.txt).
func TestPodsGetTheFormThatArrived(t *testing.T) {
	table := "tcp      6 86399 ESTABLISHED src=10.42.0.16 dst=10.43.151.114 sport=54906 dport=7400 src=10.42.0.15 dst=10.42.0.16 sport=7400 dport=54906 [ASSURED] mark=0 secctx=system_u:object_r:unlabeled_t:s0 use=1\n"
	_, inside := Senders(table, addrs("192.168.127.2"), nil, senders("10.42.0.16:54906>10.43.151.114:7400", "10.42.0.15:7400>10.42.0.16:54906"))
	if want := senders("10.42.0.16:54906>10.42.0.15:7400", "10.43.151.114:7400>10.42.0.16:54906"); !slices.Equal(inside, want) {
		t.Errorf("got %v, want %v", inside, want)
	}
}

// The lines look as on a real node. Only an end that tried again at least once waits.
func TestWaitingReadsSS(t *testing.T) {
	f := &run.Fake{}
	f.Answer("nsenter --net=/run/netns/cni-a ss -H -t -n -o state established", []byte(ssText), nil)
	f.Answer("nsenter --net=/run/netns/cni-b ss", nil, errors.New("no such network"))
	got, err := Waiting(t.Context(), f, "cni-a")
	if want := senders("10.42.0.6:7400>10.42.0.5:45108", "10.42.0.244:8000>10.42.0.240:46102"); err != nil || !slices.Equal(got, want) {
		t.Errorf("got %v, %v, want %v", got, err, want)
	}
	if _, err := Waiting(t.Context(), f, "cni-b"); err == nil || !strings.Contains(err.Error(), "cni-b") {
		t.Error(err)
	}
	// One line that cannot be read is an error, and the others still count.
	f.Answer("nsenter --net=/run/netns/cni-c ss", []byte("0 1 10.42.0.6%eth0:1 10.42.0.5:2 timer:(on,1sec,1)\n"+ssText), nil)
	if got, err := Waiting(t.Context(), f, "cni-c"); err == nil || len(got) != 2 {
		t.Errorf("%v, %v", got, err)
	}
}

func FuzzParseWaiting(f *testing.F) {
	f.Add(ssText)
	f.Fuzz(func(t *testing.T, text string) {
		ends, err := parseWaiting(text)
		if n := strings.Count(text, "timer:(on,"); len(ends) > n || err != nil && n == 0 {
			t.Errorf("%d ends and %v from %d lines with a timer", len(ends), err, n)
		}
	})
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
	if err := os.WriteFile(a+"/pages-1.img", []byte("other"), 0o600); err != nil { // the other images in the folder are not connections
		t.Fatal(err)
	}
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
