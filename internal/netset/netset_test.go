package netset

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/abd-ulbasit/kernel-swap/internal/run"
)

const real = "/proc/sys/net/core/somaxconn:1024\n/proc/sys/net/ipv4/tcp_rmem:4096\t131072\t23291488\n" +
	"/proc/sys/net/ipv4/ip_local_reserved_ports:\n/proc/sys/net/ipv4/conf/all/rp_filter:2\n"

func TestRead(t *testing.T) {
	f := &run.Fake{}
	f.Answer("nsenter --net=/run/netns/a find /proc/sys/net ", []byte(real), nil)
	got, err := Read(t.Context(), f, "/run/netns/a")
	want := map[string]string{"net.core.somaxconn": "1024", "net.ipv4.tcp_rmem": "4096 131072 23291488",
		"net.ipv4.ip_local_reserved_ports": "", "net.ipv4.conf.all.rp_filter": "2"}
	if err != nil || !maps.Equal(got, want) {
		t.Errorf("%q, %v", got, err)
	}
}

func TestWhatCannotBeReadIsAnError(t *testing.T) {
	for _, text := range []string{"", "find: no such folder\n", "/etc/passwd:x\n", "/proc/sys/net/core/somaxconn\n", "/proc/sys/net/ipv4/conf/eth0.5/x:1\n"} {
		f := &run.Fake{}
		f.Answer("nsenter", []byte(text), nil)
		if got, err := Read(t.Context(), f, "/run/netns/a"); err == nil {
			t.Errorf("%q gave %q", text, got)
		}
	}
	f := &run.Fake{}
	f.Answer("nsenter", []byte(real), errors.New("grep found nothing"))
	if _, err := Read(t.Context(), f, "/run/netns/a"); err == nil {
		t.Error("the command failed, and nobody heard of it")
	}
}

// The command itself, on a folder that looks like the real one. Without IPv6 there is no folder for it.
func TestFindTakesWhatCanBeReadAndWritten(t *testing.T) {
	dir := t.TempDir()
	for name, mode := range map[string]os.FileMode{"core/somaxconn": 0o644, "unix/max_dgram_qlen": 0o644, "ipv4/conf/eth0/rp_filter": 0o644, "ipv4/tcp_fastopen_key": 0o600,
		"netfilter/nf_log/2": 0o644, "ipv4/conf/all/mc_forwarding": 0o444, "ipv4/route/flush": 0o200, "core/stable_secret": 0o600} {
		file := filepath.Join(dir, "net", name)
		if err := errors.Join(os.MkdirAll(filepath.Dir(file), 0o755), os.WriteFile(file, []byte("1\n"), 0o600), os.Chmod(file, mode)); err != nil {
			t.Fatal(err)
		}
	}
	args := slices.Clone(find[1:])
	args[0] = dir + "/net"
	out, err := run.Real{}.Run(t.Context(), nil, find[0], args...)
	if err != nil {
		t.Fatal(err)
	}
	got, err := parse(strings.ReplaceAll(string(out), dir+"/", root))
	want := []string{"net.core.somaxconn", "net.ipv4.conf.eth0.rp_filter", "net.ipv4.tcp_fastopen_key", "net.netfilter.nf_log.2", "net.unix.max_dgram_qlen"}
	if names := slices.Sorted(maps.Keys(got)); err != nil || !slices.Equal(names, want) || find[1] != "/proc/sys/net" {
		t.Errorf("%q, %v", names, err)
	}
}

// kernel has settings that depend on each other, as the real one does (results/raw/pod-settings).
type kernel struct {
	now    map[string]string
	stuck  string // takes every value and keeps its own
	writes []string
}

func (k *kernel) Run(_ context.Context, _ []byte, name string, args ...string) ([]byte, error) {
	if name != "nsenter" || args[0] != "--net=/run/netns/a" {
		return nil, fmt.Errorf("not this network: %s %q", name, args)
	}
	if args[1] == "find" {
		var out strings.Builder
		for name, value := range k.now {
			fmt.Fprintf(&out, "/proc/sys/%s:%s\n", strings.ReplaceAll(name, ".", "/"), value)
		}
		return []byte(out.String()), nil
	}
	k.writes = append(k.writes, strings.Join(args[1:], " "))
	var err error
	for _, arg := range args[3:] {
		name, value, _ := strings.Cut(arg, "=")
		if name == "net.ipv4.ip_local_port_range" && strings.HasPrefix(value, "1000 ") && k.now["net.ipv4.ip_unprivileged_port_start"] == "1024" {
			err = errors.New("setting key: Invalid argument")
			continue
		}
		if name == "net.ipv4.ip_forward" {
			k.now["net.ipv4.conf.all.accept_redirects"] = "0"
		}
		if name != k.stuck {
			k.now[name] = value
		}
	}
	return nil, err
}

func fresh() *kernel {
	return &kernel{now: map[string]string{"net.ipv4.ip_local_port_range": "32768 60999", "net.ipv4.ip_unprivileged_port_start": "1024",
		"net.ipv4.ip_forward": "0", "net.ipv4.conf.all.accept_redirects": "0", "net.core.somaxconn": "4096"}}
}

func TestWriteTouchesOnlyWhatDiffers(t *testing.T) {
	k := fresh()
	if err := Write(t.Context(), k, "/run/netns/a", map[string]string{"net.core.somaxconn": "512", "net.ipv4.ip_forward": "0", "net.ipv4.gone_since": "1"}); err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(k.writes, []string{"sysctl -qw net.core.somaxconn=512"}) {
		t.Errorf("%q", k.writes)
	}
	if err := Write(t.Context(), k, "/run/netns/a", map[string]string{"net.core.somaxconn": "512"}); err != nil || len(k.writes) != 1 {
		t.Errorf("nothing differs: %v, %q", err, k.writes)
	}
}

func TestWriteGoesAgainOverWhatDependsOnAnother(t *testing.T) {
	want := map[string]string{"net.ipv4.ip_local_port_range": "1000 65535", "net.ipv4.ip_unprivileged_port_start": "0",
		"net.ipv4.ip_forward": "1", "net.ipv4.conf.all.accept_redirects": "1", "net.core.somaxconn": "4096"}
	k := fresh()
	if err := Write(t.Context(), k, "/run/netns/a", want); err != nil || !maps.Equal(k.now, want) {
		t.Errorf("%v, %q after %q", err, k.now, k.writes)
	}
}

func TestWriteSaysWhatTheKernelRefuses(t *testing.T) {
	k := fresh()
	err := Write(t.Context(), k, "/run/netns/a", map[string]string{"net.ipv4.ip_local_port_range": "1000 65535"})
	if err == nil || !strings.Contains(err.Error(), "ip_local_port_range: setting key: Invalid argument") || len(k.writes) != tries {
		t.Errorf("refused: %v after %d", err, len(k.writes))
	}
	k = fresh()
	k.now["net.ipv4.tcp_fastopen_key"], k.stuck = "0", "net.ipv4.tcp_fastopen_key"
	err = Write(t.Context(), k, "/run/netns/a", map[string]string{k.stuck: "secret"})
	if err == nil || !strings.Contains(err.Error(), "1 old settings") || !strings.Contains(err.Error(), "shows another value") || strings.Contains(err.Error(), "secret") {
		t.Errorf("taken and not kept: %v", err)
	}
	if err := Write(t.Context(), k, "/run/netns/b", map[string]string{k.stuck: "secret"}); err == nil {
		t.Error("the network cannot be read, and nobody heard of it")
	}
}

func FuzzParse(f *testing.F) {
	f.Add(real)
	f.Add("/proc/sys/:")
	f.Fuzz(func(t *testing.T, text string) {
		got, err := parse(text)
		if err == nil && len(got) == 0 {
			t.Error("no settings and no error")
		}
		for name := range got {
			if strings.ContainsAny(name, "/\n") {
				t.Errorf("name %q", name)
			}
		}
	})
}
