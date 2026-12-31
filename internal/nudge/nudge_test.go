package nudge

import (
	"encoding/binary"
	"encoding/hex"
	"net/netip"
	"os"
	"path/filepath"
	"slices"
	"testing"
)

// The bytes come from lab/guest/nudge.py, whose messages ended the wait of real Linux clients (results/raw/nudge).
func TestPacketIsTheOneThatWorked(t *testing.T) {
	c := Client{netip.MustParseAddrPort("10.9.0.2:41000"), netip.MustParseAddrPort("192.168.127.2:31198")}
	want := "0301455a0000000045000028000040004006f11a0a090002c0a87f02a02879dedeadbeef"
	if got := hex.EncodeToString(Packet(c, 0xDEADBEEF)); got != want {
		t.Errorf("got  %s\nwant %s", got, want)
	}
}

func TestClientsOnlyFromOutsideToUs(t *testing.T) {
	table := `tcp      6 86395 ESTABLISHED src=10.9.0.2 dst=192.168.127.2 sport=41000 dport=31198 src=10.42.0.16 dst=10.42.0.1 sport=9898 dport=31001 [ASSURED] mark=0 use=1
tcp      6 86395 ESTABLISHED src=10.42.0.2 dst=10.43.0.1 sport=33360 dport=443 src=192.168.127.2 dst=10.42.0.2 sport=6443 dport=33360 [ASSURED] mark=0 use=1
tcp      6 86395 ESTABLISHED src=192.168.127.2 dst=192.168.127.2 sport=5000 dport=6443 src=192.168.127.2 dst=192.168.127.2 sport=6443 dport=5000 [ASSURED] mark=0 use=1
tcp      6 20 TIME_WAIT src=10.9.0.3 dst=192.168.127.2 sport=41001 dport=31198 src=10.42.0.16 dst=10.42.0.1 sport=9898 dport=31001 [ASSURED] mark=0 use=1
tcp      6 86395 ESTABLISHED src=10.9.0.4 dst=192.168.127.2 sport=99999 dport=31198 src=10.42.0.16 dst=10.42.0.1 sport=9898 dport=1 mark=0 use=1
`
	got := Clients(table, []netip.Addr{netip.MustParseAddr("192.168.127.2")})
	want := []Client{{netip.MustParseAddrPort("10.9.0.2:41000"), netip.MustParseAddrPort("192.168.127.2:31198")}}
	if !slices.Equal(got, want) {
		t.Errorf("got %v, want %v", got, want)
	}
}

// image builds a tcp_stream_entry the way CRIU writes it: inq_len 5, inq_seq as given, outq_len 0, and more fields behind.
func image(seq uint32) []byte {
	e := append([]byte{1<<3 | 0, 5, 2<<3 | 0}, binary.AppendUvarint(nil, uint64(seq))...)
	e = append(e, 3<<3|0, 0, 9<<3|2, 2, 'h', 'i')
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
	got, err := Numbers([]string{a, b, filepath.Join(a, "missing")})
	if err != nil || !slices.Equal(got, []uint32{7, 4000000000}) {
		t.Errorf("got %v, %v", got, err)
	}
	if err := os.WriteFile(b+"/tcp-stream-3.img", image(9)[:13], 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := Numbers([]string{b}); err == nil {
		t.Error("a cut file must be an error")
	}
}

func FuzzInqSeq(f *testing.F) {
	f.Add(image(12345))
	f.Add([]byte{})
	f.Fuzz(func(t *testing.T, b []byte) { _, _ = inqSeq(b) }) // must not panic
}
