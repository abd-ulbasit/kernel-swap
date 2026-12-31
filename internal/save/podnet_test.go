package save

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/abd-ulbasit/kernel-swap/internal/firewall"
	"github.com/abd-ulbasit/kernel-swap/internal/node"
)

// The entry of a client that came through k3s's load balancer pod, an open one that the pod only passes on
// without translation, and one of UDP, which is not kept.
const podTable = "-A -t 86399 -u SEEN_REPLY,ASSURED -s 192.168.127.1 -d 10.42.0.9 -r 10.43.0.7 -q 10.42.0.9 -p tcp --sport 5000 --dport 7300 --reply-port-src 7300 --reply-port-dst 5000 --state ESTABLISHED -g 10.43.0.7 -n 10.42.0.9\n" +
	"-A -t 86399 -u SEEN_REPLY,ASSURED -s 192.168.127.1 -d 198.51.100.7 -r 198.51.100.7 -q 192.168.127.1 -p tcp --sport 6000 --dport 80 --reply-port-src 80 --reply-port-dst 6000 --state ESTABLISHED\n" +
	"-A -t 20 -s 10.42.0.9 -d 10.43.0.10 -r 10.43.0.10 -q 10.42.0.9 -p udp --sport 40000 --dport 53 --reply-port-src 53 --reply-port-dst 40000\n"

func TestConnectionsInsidePodNetworksAreSaved(t *testing.T) {
	w := newWorld(t)
	w.output["nsenter --net=/run/netns/cni-a conntrack -L -o save"] = podTable
	must(t, w.save(Options{}))
	got := get(t, filepath.Join(w.dir, PodConntrackFile("cni-a")))
	if !strings.Contains(got, "-g 10.43.0.7:7300 -n 10.42.0.9:5000") || !strings.Contains(got, "-d 198.51.100.7 ") || strings.Contains(got, "udp") {
		t.Errorf("%q", got)
	}
	if _, err := os.Lstat(filepath.Join(w.dir, PodConntrackFile("cni-b"))); err == nil {
		t.Error("a file for a network without connections")
	}
	w = newWorld(t)
	w.fail = "nsenter --net=/run/netns/cni-b conntrack"
	if err := w.save(Options{}); !errors.Is(err, boom) || !strings.Contains(err.Error(), "pod default/b") {
		t.Errorf("got %v", err)
	}
}

func TestRulesWithSetsStopTheSave(t *testing.T) {
	w := newWorld(t)
	w.output["iptables-legacy-save"] = "*filter\n-A KUBE-NWPLCY-X -m set --match-set KUBE-SRC-ABC src -j MARK --set-xmark 0x10000/0x10000\nCOMMIT\n"
	if err := w.save(Options{}); !errors.Is(err, firewall.ErrSets) {
		t.Errorf("got %v", err)
	}
}

// A volume of a storage driver: its disk is mounted by the kubelet, which does not run before us.
func TestVolumeThatOnlyTheKubeletMountsIsRefused(t *testing.T) {
	w := newWorld(t)
	const global = "/var/lib/kubelet/plugins/kubernetes.io/csi/driver.longhorn.io/abc/globalmount"
	const target = "/var/lib/kubelet/pods/u/volumes/kubernetes.io~csi/pvc-1/mount"
	f, err := os.OpenFile(w.l.Path("/proc/self/mountinfo"), os.O_APPEND|os.O_WRONLY, 0)
	must(t, err)
	fmt.Fprintf(f, "7 1 8:16 / %s rw - ext4 /dev/longhorn/pvc-1 rw\n8 1 8:16 / %s rw - ext4 /dev/longhorn/pvc-1 rw\n", global, target)
	must(t, f.Close())
	must(t, os.MkdirAll(w.l.Path(target), 0o755))
	w.n.Binds = append(w.n.Binds, node.Mount{Source: "/dev/longhorn/pvc-1", Target: target, Type: "ext4", Root: "/"})
	if _, err := Binds(w.l, w.n); err == nil || !strings.Contains(err.Error(), target) || !strings.Contains(err.Error(), global) {
		t.Errorf("got %v", err)
	}
}

// A machine may have the whole kubelet folder on a disk of its own. That one is mounted at boot.
func TestKubeletFolderOnItsOwnDisk(t *testing.T) {
	w := newWorld(t)
	const target = "/var/lib/kubelet/pods/u/volumes/kubernetes.io~empty-dir/x"
	f, err := os.OpenFile(w.l.Path("/proc/self/mountinfo"), os.O_APPEND|os.O_WRONLY, 0)
	must(t, err)
	fmt.Fprintf(f, "7 1 8:16 / /var/lib/kubelet rw - ext4 /dev/vdb rw\n8 1 8:16 /pods/u/volumes/kubernetes.io~empty-dir/x %s rw - ext4 /dev/vdb rw\n", target)
	must(t, f.Close())
	must(t, os.MkdirAll(w.l.Path(target), 0o755))
	w.n.Binds = []node.Mount{{Source: "/dev/vdb", Target: target, Type: "ext4", Root: "/pods/u/volumes/kubernetes.io~empty-dir/x"}}
	got, err := Binds(w.l, w.n)
	if err != nil || len(got) != 1 || got[0].Source != target {
		t.Errorf("%+v %v", got, err)
	}
}

// cancels stops the swap in the middle of the first checkpoint.
type cancels struct {
	*world
	stop context.CancelFunc
	told bool
	runs int
}

func (c *cancels) Run(ctx context.Context, stdin []byte, name string, args ...string) ([]byte, error) {
	if slices.Contains(args, "checkpoint") {
		c.runs++
		c.stop()
		c.told = c.told || ctx.Err() != nil // run.Real would now kill CRIU
	}
	return c.world.Run(ctx, stdin, name, args...)
}

func TestCancelWaitsForCRIUAndStartsNoMore(t *testing.T) {
	w := newWorld(t)
	ctx, stop := context.WithCancel(t.Context())
	c := &cancels{world: w, stop: stop}
	err := Save(ctx, c, w.l, w.n, w.dir, Options{Parallel: 1})
	if !errors.Is(err, context.Canceled) || c.told || c.runs != 1 {
		t.Errorf("error %v, CRIU told: %v, %d checkpoints", err, c.told, c.runs)
	}
}

func TestSettingsAreSaved(t *testing.T) {
	w := newWorld(t)
	put(t, w.l.Path("/proc/sys/vm/max_map_count"), "262144\n")
	must(t, w.save(Options{}))
	if got := strings.TrimSpace(get(t, filepath.Join(w.dir, SettingsFile))); got != `{"vm.max_map_count":"262144"}` {
		t.Errorf("%q", got)
	}
	w = newWorld(t)
	must(t, os.MkdirAll(w.l.Path("/proc/sys/vm/max_map_count"), 0o755))
	if err := w.save(Options{}); err == nil {
		t.Error("a setting that cannot be read, and no error")
	}
}
