// Package hold blocks pod traffic with one nftables table, and opens it again.
// Traffic stays blocked from before the freeze until the restored pods have been compared.
// If it were wrong, a client could get a reset from a kernel that has no socket for it yet,
// or the machine could stay cut off with no way to log in.
package hold

import (
	"context"
	"fmt"
	"regexp"
	"strings"

	"github.com/abd-ulbasit/kernel-swap/internal/run"
)

const table = "inet kernel_swap_hold"

// Adding the table before deleting it works whether it is there or not. "nft destroy table" would
// do the same, but not every version of nft has it. One input is one transaction.
const remove = "add table " + table + "\ndelete table " + table + "\n"

// linkName is what an interface name may be. The names become part of the input of nft.
var linkName = regexp.MustCompile(`^[A-Za-z0-9_.-]{1,15}$`)

func checkLinks(podLinks []string) error {
	for _, link := range podLinks {
		if !linkName.MatchString(link) {
			return fmt.Errorf("pod link %q is not an interface name", link)
		}
	}
	return nil
}

// allowed is what passes besides loopback: a way to log in, a way to keep the address. A login
// comes in to the SSH port and goes out from it. A packet from somebody else's port 22 is the
// answer to a pod's own connection: it must not reach a kernel that has no socket for it yet.
var (
	allowedIn  = append([]string{"tcp dport %[1]d accept"}, both...)
	allowedOut = append([]string{"tcp sport %[1]d accept"}, both...)
	both       = []string{
		"udp sport 68 udp dport 67 accept",
		"udp sport 67 udp dport 68 accept",
		"udp sport 546 udp dport 547 accept",
		"udp sport 547 udp dport 546 accept",
		"icmpv6 type { nd-neighbor-solicit, nd-neighbor-advert, nd-router-solicit, nd-router-advert } accept",
	}
)

// Rules is the input for nft. It replaces an older table of the same name in one step.
// Prerouting at -400 and postrouting at 400 come before and after all the rules of pods and services.
// podLinks are the pod bridges. All that goes through them is dropped first, so that the
// exceptions never match the traffic of a pod. A bad name is a bug in the caller: it panics.
func Rules(sshPort int, podLinks []string) string {
	if err := checkLinks(podLinks); err != nil {
		panic(err)
	}
	var b strings.Builder
	b.WriteString(remove + "table " + table + " {\n")
	chain(&b, "prerouting", -400, "iifname", allowedIn, sshPort, podLinks)
	chain(&b, "postrouting", 400, "oifname", allowedOut, sshPort, podLinks)
	b.WriteString("}\n")
	return b.String()
}

// match is iifname on the way in and oifname on the way out.
func chain(b *strings.Builder, hook string, priority int, match string, allowed []string, sshPort int, podLinks []string) {
	fmt.Fprintf(b, "\tchain %s {\n\t\ttype filter hook %s priority %d; policy drop;\n", hook, hook, priority)
	for _, link := range podLinks {
		fmt.Fprintf(b, "\t\t%s \"%s\" drop\n", match, link)
	}
	fmt.Fprintf(b, "\t\t%s \"lo\" accept\n", match)
	for _, rule := range allowed {
		if strings.Contains(rule, "%") {
			rule = fmt.Sprintf(rule, sshPort)
		}
		b.WriteString("\t\t" + rule + "\n")
	}
	b.WriteString("\t}\n")
}

// On blocks the traffic.
func On(ctx context.Context, r run.Runner, sshPort int, podLinks []string) error {
	if sshPort < 1 || sshPort > 65535 {
		return fmt.Errorf("hold traffic: SSH port %d is not between 1 and 65535", sshPort)
	}
	if err := checkLinks(podLinks); err != nil {
		return fmt.Errorf("hold traffic: %w", err)
	}
	if _, err := r.Run(ctx, []byte(Rules(sshPort, podLinks)), "nft", "-f", "-"); err != nil {
		return fmt.Errorf("hold traffic, SSH port %d: %w", sshPort, err)
	}
	return nil
}

// Is reports whether the traffic is blocked now.
func Is(ctx context.Context, r run.Runner) bool {
	_, err := r.Run(ctx, nil, "nft", append([]string{"list", "table"}, strings.Fields(table)...)...)
	return err == nil
}

// Off opens the traffic. It is fine if nothing was blocked.
func Off(ctx context.Context, r run.Runner) error {
	if _, err := r.Run(ctx, []byte(remove), "nft", "-f", "-"); err != nil {
		return fmt.Errorf("open traffic again: %w", err)
	}
	return nil
}
