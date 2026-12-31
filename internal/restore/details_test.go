package restore

import (
	"os"
	"slices"
	"strings"
	"syscall"
	"testing"

	"github.com/abd-ulbasit/kernel-swap/internal/save"
)

// A volume that was read-only must not become writable.
func TestReadOnlyStaysInTheMountOptions(t *testing.T) {
	if got := options("ro,seclabel,size=4k"); !slices.Equal(got, []string{"-o", "ro,size=4k"}) {
		t.Errorf("%q", got)
	}
}

// The folders made to mount on hold the pods' files. Others may pass through, not list or write.
func TestMountPointsAreNotOpenToAll(t *testing.T) {
	old := syscall.Umask(0) // so that the mode is the one the code asks for
	defer syscall.Umask(old)
	w := newWorld(t)
	must(t, w.restore())
	// The containers' root folders come out of run.tar, so only these are made here.
	for _, m := range slices.Concat(w.p.Node.Shm, w.p.Node.Tmpfs) {
		info, err := os.Stat(w.l.Path(m.Target))
		must(t, err)
		if info.Mode().Perm()&^0o711 != 0 {
			t.Errorf("%s: %v", m.Target, info.Mode().Perm())
		}
	}
}

// Both sides of a pair get their own saved size. The other tests save the same size for both.
func TestEachSideOfAPairKeepsItsSize(t *testing.T) {
	var all []string
	for _, c := range podCommands(save.PodNet{NetNS: "n", Eth: save.Link{Name: "eth0", MTU: 1400}, Host: save.Link{Name: "veth1", MTU: 9000}}) {
		all = append(all, strings.Join(c, " "))
	}
	text := strings.Join(all, "\n")
	for _, want := range []string{"link set veth1 address  mtu 9000 ", "link set eth0 address  mtu 1400 "} {
		if !strings.Contains(text, want) {
			t.Errorf("no %q in:\n%s", want, text)
		}
	}
}

// A node with IPv4 and IPv6 has two addresses on the bridge.
func TestTheBridgeGetsEveryAddress(t *testing.T) {
	w := newWorld(t)
	put(t, w.dir+"/"+save.NetFile, `{"Bridge":{"Addrs":["10.42.0.1/24","fd00:42::1/64"]}}`)
	must(t, restorer{ctx: t.Context(), r: w, l: w.l, dir: w.dir}.networks())
	for _, a := range []string{"10.42.0.1/24", "fd00:42::1/64"} {
		if w.at("ip addr add "+a+" dev cni0") < 0 {
			t.Errorf("no %s: %q", a, w.events)
		}
	}
}
