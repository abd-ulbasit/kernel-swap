package check

import (
	"strings"
	"testing"
)

// The new kernel needs what the restore loads by name, and what the firewall rules of today use.
func TestWhichModulesAreAskedFor(t *testing.T) {
	w := ready(t)
	freeIs(t, need)
	w.write(t, "proc/modules", "xt_comment 12288 31 - Live 0x0\nsnd_hda_intel 40960 0 - Live 0x0\nvxlan 1 0 - Live 0x0\nnf_nat 1 0 - Live 0x0\n")
	if got := w.machine(kernel); len(got) != 0 {
		t.Errorf("reasons: %q", got)
	}
	line := ""
	for _, call := range w.f.Calls() {
		if strings.HasPrefix(call.Line(), "modprobe") {
			line = call.Line() + " "
		}
	}
	for _, word := range []string{"-S " + kernel, "-n", "-a", "overlay", "veth", "br_netfilter", "nf_conntrack", "nf_conntrack_netlink", "tcp_diag", "af_packet_diag", "xt_comment", "vxlan", "nf_nat"} {
		if !strings.Contains(line, " "+word+" ") {
			t.Errorf("%q does not ask for %s", line, word)
		}
	}
	if strings.Contains(line, "snd_hda_intel") {
		t.Errorf("%q: the sound card has nothing to do with pods", line)
	}
}
