package facts

import (
	"fmt"
	"hash/crc32"
	"net"
	"slices"
	"strings"
)

// parseConntrack reads "conntrack -L -o save" and keeps the open entries whose address or port is translated.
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
			out[f["-p"]+"/"+from+">"+to] = replyFrom + ">" + replyTo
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
func open(f map[string]string) bool {
	switch f["-p"] {
	case "tcp":
		return f["--state"] == "ESTABLISHED"
	case "udp":
		return slices.Contains(strings.Split(f["-u"], ","), "ASSURED")
	}
	return false
}

func either(a, b string) string {
	if a != "" {
		return a
	}
	return b
}

func hostPort(host, port string) string { return net.JoinHostPort(host, port) }

// parseIptables gives each chain of "iptables-save" one line: its policy, how many rules, and their CRC.
// Packet counters and comment lines are left out.
func parseIptables(data []byte) (map[string]string, error) {
	rules := map[string][]string{}
	policy := map[string]string{}
	table := ""
	for _, line := range strings.Split(string(data), "\n") {
		if strings.HasPrefix(line, "[") { // counters before a rule
			_, line, _ = strings.Cut(line, "] ")
		}
		f := strings.Fields(line)
		switch {
		case line == "" || line == "COMMIT" || strings.HasPrefix(line, "#"):
		case strings.HasPrefix(line, "*"):
			table = "ip " + line[1:] + "/"
		case strings.HasPrefix(line, ":") && table != "" && len(f) >= 2:
			chain := table + f[0][1:]
			rules[chain] = append(rules[chain], []string{}...)
			if f[1] != "-" {
				policy[chain] = "policy=" + f[1] + " "
			}
		case strings.HasPrefix(line, "-A ") && table != "" && len(f) >= 2:
			rules[table+f[1]] = append(rules[table+f[1]], line)
		default:
			return nil, fmt.Errorf("not an iptables-save line: %q", line)
		}
	}
	out := map[string]string{}
	for chain, r := range rules {
		crc := crc32.Checksum([]byte(strings.Join(r, "\n")), castagnoli)
		out[chain] = fmt.Sprintf("%srules=%d crc=%08x", policy[chain], len(r), crc)
	}
	return out, nil
}
