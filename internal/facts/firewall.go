package facts

import (
	"fmt"
	"hash/crc32"
	"strings"

	"github.com/abd-ulbasit/kernel-swap/internal/firewall"
)

// rules adds one line per chain that has rules, or a policy other than ACCEPT, in any flavour.
// netns "" is the host. Pods have rules of their own, which nothing else here would miss.
func (t taker) rules(out Facts, prefix, netns string) error {
	saved, err := firewall.Save(t.ctx, t.r, netns)
	if err != nil {
		return err
	}
	return addAll(out, prefix, chains(firewall.Lines(saved)))
}

// chains puts together the lines of each "flavour table/chain": its policy, how many rules, their CRC.
func chains(lines []string) map[string]string {
	rules := map[string][]string{}
	policy := map[string]string{}
	for _, line := range lines {
		p := strings.SplitN(line, " ", 4) // flavour, table, "-A" or ":CHAIN", the rest
		if len(p) < 4 {
			p = append(p, "")
		}
		if name, ok := strings.CutPrefix(p[2], ":"); ok {
			policy[p[0]+" "+p[1]+"/"+name] = "policy=" + p[3] + " "
			continue
		}
		name, _, _ := strings.Cut(p[3], " ")
		key := p[0] + " " + p[1] + "/" + name
		rules[key] = append(rules[key], p[3])
	}
	for key := range policy {
		rules[key] = append(rules[key], []string{}...)
	}
	out := map[string]string{}
	for key, r := range rules {
		crc := crc32.Checksum([]byte(strings.Join(r, "\n")), castagnoli)
		out[key] = fmt.Sprintf("%srules=%d crc=%08x", policy[key], len(r), crc)
	}
	return out
}
