package facts

import (
	"fmt"
	"strings"

	"github.com/abd-ulbasit/kernel-swap/internal/firewall"
)

// rules adds one line per rule, and one per policy other than ACCEPT, in any flavour.
// netns "" is the host. Pods have rules of their own, which nothing else here would miss.
// Each rule has its own line, so that a rule some other program adds does not look like a lost one.
// Their order is not compared: they are loaded as one text, as they were saved.
func (t taker) rules(out Facts, prefix, netns string) error {
	saved, err := firewall.Save(t.ctx, t.r, netns)
	if err != nil {
		return err
	}
	return addAll(out, prefix, ruleFacts(firewall.Lines(saved)))
}

// ruleFacts turns "flavour table -A CHAIN rule" into "flavour table/CHAIN rule". The second of two
// equal rules has a line of its own too.
func ruleFacts(lines []string) map[string]string {
	times := map[string]int{}
	out := map[string]string{}
	for _, line := range lines {
		p := strings.SplitN(line, " ", 4) // flavour, table, "-A" or ":CHAIN", the rest
		if len(p) < 4 {
			p = append(p, "")
		}
		if name, ok := strings.CutPrefix(p[2], ":"); ok {
			out[p[0]+" "+p[1]+"/"+name] = "policy=" + p[3]
			continue
		}
		key := p[0] + " " + p[1] + "/" + p[3]
		if times[key]++; times[key] > 1 {
			key += fmt.Sprintf(" #%d", times[key])
		}
		out[key] = "there"
	}
	return out
}
