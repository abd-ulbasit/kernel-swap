package boot

import (
	"strconv"
	"strings"
)

// Both units wait for the folder of the images, /var/lib/kernel-swap, to be mounted.

// The hold unit runs before the network is up, and only after a jump.
const holdUnit = `[Unit]
Description=kernel-swap: hold pod traffic after a kernel swap
DefaultDependencies=no
RequiresMountsFor=/var/lib/kernel-swap
Before=network-pre.target
Wants=network-pre.target
# These would flush the tables and take the block with them.
After=nftables.service firewalld.service
ConditionKernelCommandLine=kernelswap.id

[Service]
Type=oneshot
RemainAfterExit=yes
ExecStart=BINARY hold

[Install]
WantedBy=sysinit.target
`

// The boot unit has no condition: a normal boot must also destroy old images.
// It has no Requires= either way, so its failure never stops k3s. KillMode=process keeps
// the restored pods alive when the unit's own process ends.
const bootUnit = `[Unit]
Description=kernel-swap: restore the pods, or destroy their images, before k3s starts
After=local-fs.target dbus.service systemd-modules-load.service kernel-swap-hold.service
Wants=dbus.service
Before=k3s.service
RequiresMountsFor=/var/lib/kernel-swap

[Service]
Type=oneshot
RemainAfterExit=yes
KillMode=process
# Long enough to read 8 GiB of images twice from a disk that does 20 MB/s.
TimeoutStartSec=1800
ExecStart=BINARY boot
# Whatever happened, a timeout too, the machine must not stay cut off. This opens the traffic. If the
# program was killed half way through a restore, it restarts the machine instead.
ExecStopPost=-BINARY hold off

[Install]
WantedBy=multi-user.target
`

// Whoever starts k3s, by hand too, ends the life of a sealed plan and of a loaded kernel first:
// images must never meet newer files.
const k3sDropIn = `[Service]
ExecStartPre=-BINARY discard
`

// Units returns the two unit files and the drop-in for k3s, by path below the unit folder, for the program at path binary.
func Units(binary string) map[string]string {
	// systemd reads % as the start of a specifier and splits ExecStart at spaces.
	word := strings.ReplaceAll(binary, "%", "%%")
	if strings.ContainsAny(word, " \t\n\"'\\;") {
		word = strconv.Quote(word)
	}
	return map[string]string{
		"kernel-swap-hold.service":       strings.ReplaceAll(holdUnit, "BINARY", word),
		"kernel-swap-boot.service":       strings.ReplaceAll(bootUnit, "BINARY", word),
		"k3s.service.d/kernel-swap.conf": strings.ReplaceAll(k3sDropIn, "BINARY", word),
	}
}
