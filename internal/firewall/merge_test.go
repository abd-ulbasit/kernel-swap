package firewall

import (
	"maps"
	"strings"
	"testing"
)

const (
	boot = "*filter\n:INPUT ACCEPT [0:0]\n:SSH - [0:0]\n-A INPUT -j SSH\n-A SSH -j ACCEPT\nCOMMIT\n"
	kube = "*filter\n:FORWARD DROP [0:0]\n:INPUT DROP [0:0]\n:KUBE - [0:0]\n-A INPUT -j KUBE\n-A KUBE -j DROP\nCOMMIT\n*nat\n:KUBE - [0:0]\n-A PREROUTING -j KUBE\nCOMMIT\n"
)

func TestMergeKeepsWhatOthersWrote(t *testing.T) {
	const nft = "iptables-nft"
	both := strings.Replace(kube, "COMMIT\n", ":SSH - [0:0]\n-A INPUT -j SSH\n-A SSH -j ACCEPT\nCOMMIT\n", 1)
	for name, c := range map[string]struct{ now, want string }{
		"nobody wrote":           {kube, boot},
		"ours are not there yet": {boot, boot},
		"both are there":         {both, boot},
		"a rule of fail2ban": {
			strings.Replace(kube, "-A INPUT -j KUBE\n", "-A INPUT -s 192.0.2.1/32 -j DROP\n-A INPUT -j KUBE\n", 1),
			strings.Replace(boot, "COMMIT", "-A INPUT -s 192.0.2.1/32 -j DROP\nCOMMIT", 1)},
		"a chain that is still empty": {
			strings.Replace(kube, "-A INPUT -j KUBE\n", ":F2B - [0:0]\n-A INPUT -j F2B\n-A INPUT -j KUBE\n", 1),
			"*filter\n:F2B - [0:0]\n:INPUT ACCEPT [0:0]\n:SSH - [0:0]\n-A INPUT -j SSH\n-A SSH -j ACCEPT\n-A INPUT -j F2B\nCOMMIT\n"},
		"the same rule twice": {
			strings.Replace(kube, "-A KUBE -j DROP\n", "-A KUBE -j DROP\n-A KUBE -j DROP\n", 1),
			strings.Replace(strings.Replace(boot, ":SSH", ":KUBE - [0:0]\n:SSH", 1), "COMMIT", "-A KUBE -j DROP\nCOMMIT", 1)},
		"somebody opened the door again": {strings.Replace(kube, ":INPUT DROP", ":INPUT ACCEPT", 1), boot},
		"somebody closed one that both had open": {
			strings.Replace(kube, "*nat\n", "*nat\n:POSTROUTING DROP [0:0]\n:OUTPUT ACCEPT [5:300]\n", 1),
			boot + "*nat\n:OUTPUT ACCEPT [5:300]\n:POSTROUTING DROP [0:0]\nCOMMIT\n"},
		"a table that nobody had": {
			kube + "*mangle\n-A OUTPUT -j ACCEPT\nCOMMIT\n",
			boot + "*mangle\n:OUTPUT ACCEPT [0:0]\n-A OUTPUT -j ACCEPT\nCOMMIT\n"},
	} {
		got := Merge(Rules{nft: boot}, Rules{nft: kube}, Rules{nft: c.now})
		if !maps.Equal(got, Rules{nft: c.want}) {
			t.Errorf("%s:\n%s\nwant\n%s", name, got[nft], c.want)
		}
	}
	open := strings.Replace(kube, ":INPUT DROP", ":INPUT ACCEPT", 1)
	for now, want := range map[string]string{":INPUT DROP [7:9]": ":INPUT DROP [7:9]", ":INPUT ACCEPT [7:9]": ":INPUT ACCEPT [0:0]"} {
		got := Merge(Rules{nft: boot}, Rules{nft: open}, Rules{nft: strings.Replace(open, ":INPUT ACCEPT [0:0]", now, 1)})[nft]
		if got != strings.Replace(boot, ":INPUT ACCEPT [0:0]", want, 1) {
			t.Errorf("both had it open, and now it is %s:\n%s", now, got)
		}
	}
	got := Merge(Rules{}, Rules{nft: kube}, Rules{nft: kube, "ip6tables-legacy": boot})
	if !maps.Equal(got, Rules{"ip6tables-legacy": boot}) {
		t.Errorf("another flavour: %q", got)
	}
}

// Whatever the machine holds, a rule is kept, or it was known. And the result can be read again.
func FuzzMerge(f *testing.F) {
	f.Add(boot, kube, kube)
	f.Add("", kube, boot)
	f.Fuzz(func(t *testing.T, own, loaded, now string) {
		for _, text := range []*string{&own, &loaded, &now} {
			clean, err := tidy(*text)
			if err != nil {
				t.Skip()
			}
			*text = clean
		}
		const nft = "iptables-nft"
		out := Merge(Rules{nft: own}, Rules{nft: loaded}, Rules{nft: now})
		if _, err := tidy(out[nft]); err != nil {
			t.Fatalf("%v in %q", err, out[nft])
		}
		all := map[string]bool{}
		for _, line := range Lines(Rules{nft: out[nft] + loaded + own}) {
			all[line] = true
		}
		for _, line := range Lines(Rules{nft: now}) {
			if !strings.Contains(line, " :") && !all[line] {
				t.Errorf("%q is gone", line)
			}
		}
	})
}
