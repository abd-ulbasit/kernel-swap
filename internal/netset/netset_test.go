package netset

import (
	"errors"
	"maps"
	"strings"
	"testing"

	"github.com/abd-ulbasit/kernel-swap/internal/run"
)

const real = "/proc/sys/net/core/somaxconn:1024\n/proc/sys/net/ipv4/tcp_rmem:4096\t131072\t23291488\n" +
	"/proc/sys/net/ipv4/ip_local_reserved_ports:\n/proc/sys/net/ipv4/conf/all/rp_filter:2\n"

func TestRead(t *testing.T) {
	f := &run.Fake{}
	f.Answer("nsenter --net=/run/netns/a find /proc/sys/net/core", []byte(real), nil)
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

func TestWriteTouchesOnlyWhatDiffers(t *testing.T) {
	want := map[string]string{"net.core.somaxconn": "512", "net.ipv4.tcp_rmem": "1 2 3", "net.ipv4.conf.all.rp_filter": "2", "net.ipv4.gone_since": "1"}
	f := &run.Fake{}
	f.Answer("nsenter --net=/run/netns/a find", []byte(real), nil)
	if err := Write(t.Context(), f, "/run/netns/a", want); err != nil {
		t.Fatal(err)
	}
	if got := f.Calls(); len(got) != 2 || got[1].Line() != "nsenter --net=/run/netns/a sysctl -qw net.core.somaxconn=512 net.ipv4.tcp_rmem=1 2 3" {
		t.Errorf("%v", got)
	}
	f = &run.Fake{}
	f.Answer("nsenter --net=/run/netns/a find", []byte(real), nil)
	if err := Write(t.Context(), f, "/run/netns/a", map[string]string{"net.core.somaxconn": "1024"}); err != nil || len(f.Calls()) != 1 {
		t.Errorf("nothing differs: %v, %v", err, f.Calls())
	}
	f = &run.Fake{}
	f.Answer("nsenter --net=/run/netns/a find", []byte(real), nil)
	f.Answer("nsenter --net=/run/netns/a sysctl", nil, errors.New("read-only"))
	if err := Write(t.Context(), f, "/run/netns/a", want); err == nil {
		t.Error("the setting was refused, and nobody heard of it")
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
