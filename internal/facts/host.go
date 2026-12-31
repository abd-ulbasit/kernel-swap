package facts

import (
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"net"
	"strings"

	"github.com/abd-ulbasit/kernel-swap/internal/node"
)

// parseConntrack reads "conntrack -L -o save" and keeps the open TCP entries whose address or port is
// translated. UDP entries run out by themselves.
// The key is the original direction, the value the reply. Timeouts and marks are left out.
func parseConntrack(data []byte) (map[string]string, error) {
	out := map[string]string{}
	for _, line := range strings.Split(string(data), "\n") {
		if line == "" {
			continue
		}
		if !strings.HasPrefix(line, "-A ") {
			return nil, fmt.Errorf("not a conntrack entry: %q", line)
		}
		f := flags(line)
		if !open(f) {
			continue
		}
		// With translation, -g (destination) stands in for -r and -n (source) for -q.
		from, to := hostPort(f["-s"], f["--sport"]), hostPort(f["-d"], f["--dport"])
		replyFrom := hostPort(either(f["-r"], f["-g"]), f["--reply-port-src"])
		replyTo := hostPort(either(f["-q"], f["-n"]), f["--reply-port-dst"])
		if replyFrom != to || replyTo != from {
			if err := add(out, "tcp/"+from+">"+to, replyFrom+">"+replyTo); err != nil {
				return nil, err
			}
		}
	}
	return out, nil
}

// hostNAT takes the translated connections of the machine, without those a program of the machine
// itself opened: that program ends with the old kernel, so nobody misses its connection. It may also
// give up between the facts and the save. One "curl" to a service then looked like a loss, and every
// pod started again.
func (t taker) hostNAT(out Facts) error {
	data, err := t.r.Run(t.ctx, nil, "ip", "-j", "addr")
	if err != nil {
		return err
	}
	own, err := addresses(data)
	if err != nil {
		return fmt.Errorf("output of ip -j addr: %w", err)
	}
	return t.command(out, "host/nat/", func(data []byte) (map[string]string, error) {
		entries, err := parseConntrack(data)
		maps.DeleteFunc(entries, func(key, _ string) bool {
			client, _, _ := strings.Cut(strings.TrimPrefix(key, "tcp/"), ">")
			ip, _, err := net.SplitHostPort(client)
			return err == nil && own[ip]
		})
		return entries, err
	}, "conntrack", "-L", "-o", "save")
}

// addresses are the machine's own ones. None at all would mean that the question was wrong.
func addresses(data []byte) (map[string]bool, error) {
	var links []struct {
		Info []struct {
			Local string `json:"local"`
		} `json:"addr_info"`
	}
	if err := json.Unmarshal(data, &links); err != nil {
		return nil, err
	}
	own := map[string]bool{}
	for _, l := range links {
		for _, a := range l.Info {
			own[a.Local] = true
		}
	}
	if len(own) == 0 {
		return nil, errors.New("the machine has no address")
	}
	return own, nil
}

// flags turns "-s 10.0.0.1 --sport 80" into a map.
func flags(line string) map[string]string {
	out := map[string]string{}
	words := strings.Fields(line)
	for i := 0; i+1 < len(words); i++ {
		if strings.HasPrefix(words[i], "-") && !strings.HasPrefix(words[i+1], "-") {
			out[words[i]] = words[i+1]
		}
	}
	return out
}

// open reports whether the entry is a connection that has to live on.
func open(f map[string]string) bool { return f["-p"] == "tcp" && f["--state"] == "ESTABLISHED" }

func either(a, b string) string {
	if a != "" {
		return a
	}
	return b
}

func hostPort(host, port string) string { return net.JoinHostPort(host, port) }

// settings are the machine's kernel settings that a pod may depend on.
func (t taker) settings(out Facts) error {
	for _, name := range node.HostSettings {
		value, ok, err := node.ReadSetting(t.l, name)
		if err != nil {
			return err
		}
		if !ok {
			continue
		}
		if err := add(out, "host/sysctl/"+name, value); err != nil {
			return err
		}
	}
	return nil
}
