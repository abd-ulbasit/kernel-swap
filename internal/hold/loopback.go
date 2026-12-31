package hold

import (
	"context"
	"fmt"
	"strings"

	"github.com/abd-ulbasit/kernel-swap/internal/run"
)

const loopbackTable = "inet kernel_swap_loopback"

const removeLoopback = "add table " + loopbackTable + "\ndelete table " + loopbackTable + "\n"

const holdLoopback = removeLoopback + `table ` + loopbackTable + ` {
	chain input {
		type filter hook input priority -400; policy accept;
		iifname "lo" drop
	}
}
`

// Loopback blocks, or opens again, what a pod sends to itself. netns is the name of its network.
//
// Why: the containers of a pod come back one after the other. The first one may send at once on
// its open connection to the second. There is no socket for it yet, and the kernel would answer
// with a reset, which ends the connection. A dropped packet is only sent again.
func Loopback(ctx context.Context, r run.Runner, netns string, block bool) error {
	if netns == "" || strings.Contains(netns, "/") || netns == "." || netns == ".." {
		return fmt.Errorf("hold loopback: %q is not the name of a network namespace", netns)
	}
	input, word := removeLoopback, "open"
	if block {
		input, word = holdLoopback, "hold"
	}
	if _, err := r.Run(ctx, []byte(input), "nsenter", "--net=/run/netns/"+netns, "nft", "-f", "-"); err != nil {
		return fmt.Errorf("%s loopback in network %s: %w", word, netns, err)
	}
	return nil
}
