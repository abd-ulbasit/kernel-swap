package check

import (
	"testing"

	"github.com/abd-ulbasit/kernel-swap/internal/run"
)

func FuzzSpec(f *testing.F) {
	f.Add([]byte(`{"linux":{"devices":[{"path":"/dev/x"}],"resources":{"devices":[{"allow":true}]},"namespaces":[{"type":"user"}]},"annotations":{"a":"b"}}`))
	f.Fuzz(func(t *testing.T, data []byte) { specReasons("c", data, true, 1) })
}

func FuzzInterfaces(f *testing.F) {
	f.Add([]byte(`[{"ifname":"lo","addr_info":[{"local":"::1"}]},{"ifname":"eth0"}]`))
	f.Fuzz(func(t *testing.T, data []byte) {
		r := &run.Fake{}
		r.Answer("ip", data, nil)
		interfaceReasons(t.Context(), r, "x")
	})
}

func FuzzMultipath(f *testing.F) {
	f.Add([]byte("mptcp LISTEN 0 4096 *:8080 *:*\n"))
	f.Fuzz(func(t *testing.T, data []byte) { socketReasons(data) })
}

func FuzzUnixSockets(f *testing.F) {
	f.Add([]byte("u_str ESTAB 0 0 /run/a b.sock 501 * 601\nu_str LISTEN 0 9 @x 5 * 0\n"))
	f.Fuzz(func(t *testing.T, data []byte) {
		pairs, err := unixPairs(data)
		for _, p := range pairs {
			if err != nil || p.own == "" || p.peer == "" || p.peer == "0" {
				t.Errorf("%q: %v %v", data, pairs, err)
			}
		}
	})
}

func FuzzVersion(f *testing.F) {
	f.Add("Version: 4.3\nGitID: v4.3\n")
	f.Fuzz(func(t *testing.T, s string) { criuVersion(s) })
}
