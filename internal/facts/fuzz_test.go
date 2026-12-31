package facts

import (
	"strings"
	"testing"
)

// seed adds a file of the real node, cut to keep the fuzzer quick.
func seed(f *testing.F, name string) {
	data := saved(f, name)
	f.Add([]byte(data[:min(len(data), 2000)]))
}

func clean(t *testing.T, facts map[string]string, err error) {
	for key := range facts {
		if err == nil && (key == "" || strings.ContainsRune(key, '\n')) {
			t.Errorf("bad key %q", key)
		}
	}
}

func FuzzSS(f *testing.F) {
	seed(f, "ss.cni-27f8c294-9d9b-ade4-9e4c-c9b28c621af5.txt")
	f.Add([]byte("ESTAB 0 0 a b rcv_wnd:x wscale:\n"))
	f.Fuzz(func(t *testing.T, data []byte) {
		got, err := parseSS(data)
		clean(t, got, err)
	})
}

func FuzzConntrack(f *testing.F) {
	seed(f, "conntrack-save.txt")
	f.Fuzz(func(t *testing.T, data []byte) {
		got, err := parseConntrack(data)
		clean(t, got, err)
	})
}

func FuzzIptables(f *testing.F) {
	seed(f, "iptables-save.txt")
	f.Add([]byte("*nat\n:A - [0:0]\n[1:2]\n-A\n"))
	f.Fuzz(func(t *testing.T, data []byte) {
		got, err := parseIptables(data)
		clean(t, got, err)
	})
}

func FuzzAddr(f *testing.F) {
	seed(f, "addr.host.json")
	f.Add([]byte(`[{"ifname":"a"}]`))
	f.Fuzz(func(t *testing.T, data []byte) { parseAddr(data) })
}

func FuzzRoute(f *testing.F) {
	seed(f, "route.cni-75220084-1f85-5065-7279-4240697581f6.json")
	f.Add([]byte(`[null,{"a":{"b":[1]}}]`))
	f.Fuzz(func(t *testing.T, data []byte) { parseRoute(data) })
}

func FuzzStatus(f *testing.F) {
	f.Add([]byte("Name:\tx\nNSpid:\t9014\t1\n"))
	f.Add([]byte("NSpid:\n"))
	f.Fuzz(func(t *testing.T, data []byte) {
		if pid, err := parseStatus(data); err == nil && pid == "" {
			t.Error("empty process number")
		}
	})
}
