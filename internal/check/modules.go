package check

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"slices"
	"strings"

	"github.com/abd-ulbasit/kernel-swap/internal/node"
	"github.com/abd-ulbasit/kernel-swap/internal/restore"
	"github.com/abd-ulbasit/kernel-swap/internal/run"
)

// criuModules are what CRIU and conntrack need to see sockets and connections. The config of the kernel
// only says that they were built, and distributions pack them apart from it.
var criuModules = []string{"nf_conntrack_netlink", "nf_tables", "unix_diag", "tcp_diag", "udp_diag", "af_packet_diag", "netlink_diag"}

// networkModules: the firewall rules and the pods' network of today need these, if they are loaded.
var networkModules = []string{"xt_", "nft_", "nf_", "ipt_", "ip6t_", "ip_set", "bridge", "vxlan"}

// moduleReasons asks whether every module that the restore needs is installed for the new kernel.
// Built in is as good.
func moduleReasons(ctx context.Context, r run.Runner, l node.Layout, kernel string) []string {
	loaded, err := os.ReadFile(l.Path("/proc/modules"))
	if err != nil && !errors.Is(err, fs.ErrNotExist) { // a kernel without modules has no such file
		return []string{fmt.Sprintf("cannot tell which modules are in use: %v", err)}
	}
	need := slices.Concat(restore.Modules, criuModules)
	for line := range strings.Lines(string(loaded)) {
		name, _, _ := strings.Cut(line, " ")
		if slices.ContainsFunc(networkModules, func(p string) bool { return strings.HasPrefix(name, p) }) && !slices.Contains(need, name) {
			need = append(need, name)
		}
	}
	// -n: only look.
	if _, err := r.Run(ctx, nil, "modprobe", append([]string{"-S", kernel, "-n", "-a"}, need...)...); err != nil {
		return []string{fmt.Sprintf("kernel %s does not have all modules that the restore needs: %v", kernel, err)}
	}
	return nil
}
