package facts

import (
	"fmt"
	"net"
	"strings"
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
