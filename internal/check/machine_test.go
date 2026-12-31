package check

import (
	"context"
	"errors"
	"fmt"
	"os"
	"strings"
	"testing"
)

const kernel = "6.99.0"

// ready is a world in which a swap can start.
func ready(t *testing.T) *world {
	t.Helper()
	w := newWorld(t)
	w.write(t, "boot/vmlinuz-"+kernel, "k")
	w.write(t, "boot/initramfs-"+kernel+".img", "i")
	config := "# comment\n"
	for i, option := range kernelOptions {
		config += option + "=" + []string{"y", "m"}[i%2] + "\n"
	}
	w.write(t, "boot/config-"+kernel, config)
	w.write(t, "sys/fs/cgroup/cgroup.controllers", "cpu memory\n")
	w.write(t, "sys/fs/selinux/enforce", "0")
	for _, p := range w.n.Pods {
		for _, c := range p.Containers {
			w.write(t, "sys/fs/cgroup/"+c.Cgroup+"/memory.current", "1048576\n")
		}
	}
	w.write(t, strings.TrimPrefix(w.n.Shm[0].Target, "/")+"/file", strings.Repeat("x", 1000))
	for _, m := range w.n.Shm[1:] {
		if err := os.MkdirAll(w.l.Path(m.Target), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	w.f.Answer("criu --version", []byte("Version: 4.3\nGitID: v4.3\n"), nil)
	return w
}

// need is 17 containers of 1 MiB, 1000 bytes of shared memory and 512 MiB.
const need = 17<<20 + 1000 + 512<<20

func freeIs(t *testing.T, n uint64) {
	old := freeBytes
	freeBytes = func(string) (uint64, error) { return n, nil }
	t.Cleanup(func() { freeBytes = old })
}

func (w *world) machine(k string) []string {
	return Machine(context.Background(), w.f, w.l, w.n, k, "/var/lib/kernel-swap")
}

func TestReadyMachine(t *testing.T) {
	w := ready(t)
	freeIs(t, need)
	if got := w.machine(kernel); len(got) != 0 {
		t.Errorf("reasons: %q", got)
	}
}

func TestMachineReasons(t *testing.T) {
	remove := func(path string) func(*testing.T, *world) {
		return func(t *testing.T, w *world) {
			if err := os.Remove(w.l.Path(path)); err != nil {
				t.Fatal(err)
			}
		}
	}
	write := func(path, text string) func(*testing.T, *world) {
		return func(t *testing.T, w *world) { w.write(t, path, text) }
	}
	tool := func(line string) func(*testing.T, *world) {
		return func(_ *testing.T, w *world) { w.f.Answer(line, nil, errors.New("not found")) }
	}
	criu := func(out string) func(*testing.T, *world) {
		return func(_ *testing.T, w *world) { w.f.Answer("criu --version", []byte(out), nil) }
	}
	type c struct {
		name  string
		plant func(*testing.T, *world)
		words []string
	}
	cases := []c{
		{"no kernel", remove("/boot/vmlinuz-" + kernel), []string{"vmlinuz-" + kernel}},
		{"no initramfs", remove("/boot/initramfs-" + kernel + ".img"), []string{"initramfs-" + kernel}},
		{"no config", remove("/boot/config-" + kernel), []string{"config-" + kernel}},
		{"old criu", criu("Version: 4.2\n"), []string{"criu", "4.2", "4.3"}},
		{"much older criu", criu("Version: 3.19\n"), []string{"3.19"}},
		{"odd criu", criu("hello"), []string{"criu", "version"}},
		{"selinux", write("sys/fs/selinux/enforce", "1"), []string{"SELinux", "enforcing"}},
		{"cgroup v1", remove("/sys/fs/cgroup/cgroup.controllers"), []string{"cgroup v1"}},
	}
	for _, name := range []string{"criu", "conntrack", "nft", "kexec", "tar"} {
		cases = append(cases, c{"no " + name, tool(name + " --version"), []string{name, "not found"}})
	}
	for _, o := range []string{"CONFIG_CHECKPOINT_RESTORE", "CONFIG_KEXEC_FILE", "CONFIG_NF_CONNTRACK_NETLINK"} {
		cases = append(cases, c{"no " + o, func(t *testing.T, w *world) {
			data, _ := os.ReadFile(w.l.Path("/boot/config-" + kernel))
			text := strings.Replace(string(data), o+"=", "# "+o+" is not set ", 1)
			w.write(t, "boot/config-"+kernel, text)
		}, []string{o, kernel}})
	}
	for _, one := range cases {
		t.Run(one.name, func(t *testing.T) {
			w := ready(t)
			freeIs(t, need)
			one.plant(t, w)
			got := w.machine(kernel)
			if len(got) != 1 {
				t.Fatalf("want one reason: %q", got)
			}
			for _, word := range one.words {
				if !strings.Contains(got[0], word) {
					t.Errorf("%q does not say %q", got[0], word)
				}
			}
		})
	}
}

func TestInitrdName(t *testing.T) {
	w := ready(t)
	freeIs(t, need)
	os.Rename(w.l.Path("/boot/initramfs-"+kernel+".img"), w.l.Path("/boot/initrd.img-"+kernel))
	if got := w.machine(kernel); len(got) != 0 {
		t.Errorf("reasons: %q", got)
	}
}

func TestDisk(t *testing.T) {
	w := ready(t)
	freeIs(t, need-1)
	got := w.machine(kernel)
	if len(got) != 1 || !strings.Contains(got[0], "/var/lib/kernel-swap") || !strings.Contains(got[0], fmt.Sprint(need)) {
		t.Errorf("reasons: %q", got)
	}
}

// A figure that cannot be read must stop the swap, not count as nothing.
func TestDiskWhenItCannotBeKnown(t *testing.T) {
	for name, harm := range map[string]func(*world){
		"memory": func(w *world) {
			os.Remove(w.l.Path("/sys/fs/cgroup/" + w.n.Pods[0].Containers[0].Cgroup + "/memory.current"))
		},
		"shm":  func(w *world) { os.RemoveAll(w.l.Path(w.n.Shm[1].Target)) },
		"free": func(*world) { freeBytes = func(string) (uint64, error) { return 0, errors.New("no statfs") } },
	} {
		w := ready(t)
		freeIs(t, need)
		harm(w)
		if got := w.machine(kernel); len(got) != 1 || !strings.Contains(got[0], "disk") {
			t.Errorf("%s: %q", name, got)
		}
	}
}

// The folder for the images may not be there yet: the disk it will be on is asked.
func TestFreeBytesOfAFolderNotYetThere(t *testing.T) {
	n, err := freeBytes(t.TempDir() + "/a/b")
	if err != nil || n == 0 {
		t.Errorf("%d %v", n, err)
	}
}

func TestBadKernelName(t *testing.T) {
	w := ready(t)
	freeIs(t, need)
	for _, k := range []string{"", "../x", "a/b"} {
		if got := w.machine(k); len(got) != 1 || !strings.Contains(got[0], "not a kernel release") {
			t.Errorf("%q: %q", k, got)
		}
	}
}
