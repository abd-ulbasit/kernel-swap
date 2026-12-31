package firewall

import (
	"errors"
	"strings"
	"testing"

	"github.com/abd-ulbasit/kernel-swap/internal/run"
)

// made is what "nft -j list ruleset" (nft 1.1.3) printed for tables that iptables-nft 1.8.11 made.
const made = `{"metainfo":{"version":"1.1.3","json_schema_version":1}},
{"table":{"family":"ip","name":"filter","handle":1}},
{"chain":{"family":"ip","table":"filter","name":"FORWARD","handle":1,"type":"filter","hook":"forward","prio":0,"policy":"drop"}},
{"rule":{"family":"ip","table":"filter","chain":"FORWARD","handle":3,"expr":[{"match":{"op":"==","left":{"payload":{"protocol":"ip","field":"daddr"}},"right":"10.43.222.33"}},{"match":{"op":"==","left":{"payload":{"protocol":"tcp","field":"dport"}},"right":80}},{"counter":{"packets":0,"bytes":0}},{"drop":null}]}},
{"table":{"family":"ip","name":"nat","handle":2}},
{"chain":{"family":"ip","table":"nat","name":"POSTROUTING","handle":3,"type":"nat","hook":"postrouting","prio":100,"policy":"accept"}},
{"rule":{"family":"ip","table":"nat","chain":"POSTROUTING","handle":4,"expr":[{"match":{"op":"==","left":{"payload":{"protocol":"ip","field":"protocol"}},"right":"tcp"}},{"counter":{"packets":0,"bytes":0}},{"xt":{"type":"target","name":"MASQUERADE"}}]}},
{"table":{"family":"ip","name":"mangle","handle":3}},
{"chain":{"family":"ip","table":"mangle","name":"X-CHAIN","handle":1}},
{"table":{"family":"ip6","name":"filter","handle":4}},
{"chain":{"family":"ip6","table":"filter","name":"INPUT","handle":1,"type":"filter","hook":"input","prio":0,"policy":"accept"}},
{"rule":{"family":"ip6","table":"filter","chain":"INPUT","handle":2,"expr":[{"match":{"op":"==","left":{"meta":{"key":"l4proto"}},"right":"udp"}},{"xt":{"type":"match","name":"comment"}},{"counter":{"packets":0,"bytes":0}},{"jump":{"target":"X"}}]}},
{"rule":{"family":"ip","table":"filter","chain":"FORWARD","expr":[{"match":{"op":"==","left":{"&":[{"payload":{"protocol":"tcp","field":"flags"}},{"|":["fin","syn","rst","ack"]}]},"right":"syn"}},{"match":{"op":"==","left":{"&":[{"meta":{"key":"mark"}},1]},"right":1}},{"match":{"op":"!=","left":{"&":[{"payload":{"protocol":"ip","field":"frag-off"}},8191]},"right":0}},{"counter":{"packets":0,"bytes":0}},{"return":null}]}},
{"table":{"family":"inet","name":"kernel_swap_hold","handle":5}},
{"chain":{"family":"inet","table":"kernel_swap_hold","name":"prerouting","handle":1,"type":"filter","hook":"prerouting","prio":-400,"policy":"drop"}},
{"table":{"family":"inet","name":"CRIU-42","handle":6}},
{"set":{"family":"inet","table":"CRIU-42","name":"s","type":"ipv4_addr","handle":1}}`

func foreign(t *testing.T, objects string) string {
	t.Helper()
	f := &run.Fake{}
	f.Answer("nsenter --net=/run/netns/n nft -j list ruleset", []byte(`{"nftables":[`+objects+`]}`), nil)
	got, err := Foreign(ctx, f, "n")
	if err != nil {
		t.Fatal(err)
	}
	return got
}

func TestIptablesTablesAreNotForeign(t *testing.T) {
	if got := foreign(t, made); got != "" {
		t.Errorf("got %q", got)
	}
}

// Each of these is something iptables-nft-save would leave out or, worse, print as a broader rule.
func TestForeign(t *testing.T) {
	rule := func(expr string) string {
		return `{"rule":{"family":"ip","table":"filter","chain":"FORWARD","expr":[` + expr + `]}}`
	}
	const count = `{"counter":{"packets":0,"bytes":0}},{"accept":null}`
	match := func(left, right string) string {
		return rule(`{"match":{"op":"==","left":` + left + `,"right":` + right + `}},` + count)
	}
	const saddr = `{"payload":{"protocol":"ip","field":"saddr"}}`
	for name, more := range map[string]string{
		"own table":      `{"table":{"family":"inet","name":"firewalld"}}`,
		"inet filter":    `{"table":{"family":"inet","name":"filter"}}`,
		"own name":       `{"table":{"family":"ip","name":"mine"}}`,
		"a set":          `{"set":{"family":"ip","table":"filter","name":"s"}}`,
		"a map":          `{"map":{"family":"ip","table":"filter","name":"m"}}`,
		"own chain name": `{"chain":{"family":"ip","table":"filter","name":"mine","type":"filter","hook":"input","prio":0}}`,
		"wrong hook":     `{"chain":{"family":"ip","table":"filter","name":"INPUT","type":"filter","hook":"forward","prio":0}}`,
		"no counter":     rule(`{"accept":null}`),
		"set by name":    match(saddr, `"@s"`),
		"set in place":   match(saddr, `{"set":["1.1.1.1","2.2.2.2"]}`),
		"connection":     match(`{"ct":{"key":"state"}}`, `"new"`),
		"masked ct":      match(`{"&":[{"ct":{"key":"mark"}},1]}`, `1`),
		"another field":  match(`{"payload":{"protocol":"ip","field":"ttl"}}`, `5`),
		"another meta":   match(`{"meta":{"key":"skuid"}}`, `0`),
		"a statement":    rule(`{"mangle":{"key":{"meta":{"key":"mark"}},"value":5}},` + count),
		"unknown object": `{"gizmo":{"family":"ip","table":"filter"}}`,
	} {
		got := foreign(t, made+","+more)
		if !strings.Contains(got, "nft table") {
			t.Errorf("%s: %q", name, got)
		}
	}
}

func TestForeignCannotLook(t *testing.T) {
	for name, out := range map[string]string{"not json": "table ip x {}", "other json": `{}`} {
		f := &run.Fake{}
		f.Answer("nft", []byte(out), nil)
		if _, err := Foreign(ctx, f, ""); err == nil {
			t.Errorf("%s: no error", name)
		}
	}
	f := &run.Fake{}
	f.FailNth(1, errors.New("no nft"))
	if _, err := Foreign(ctx, f, ""); err == nil {
		t.Error("no error")
	}
}

func FuzzForeign(f *testing.F) {
	f.Add([]byte(`{"nftables":[` + made + `]}`))
	f.Fuzz(func(t *testing.T, data []byte) { judge(data) })
}
