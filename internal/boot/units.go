package boot

import "strings"

// Program is where prepare puts the program, and what the units start. A person may run it from
// anywhere, but a folder such as /tmp is empty after the jump, and /home may be mounted too late.
const Program = "/usr/local/libexec/kernel-swap/kernel-swap"

// Both units wait for the folder of the images and for that of the program to be mounted.

// The hold unit runs before the network is up, and only after a jump.
const holdUnit = `[Unit]
Description=kernel-swap: hold pod traffic after a kernel swap
DefaultDependencies=no
RequiresMountsFor=/var/lib/kernel-swap /usr/local/libexec/kernel-swap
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
RequiresMountsFor=/var/lib/kernel-swap /usr/local/libexec/kernel-swap

[Service]
Type=oneshot
RemainAfterExit=yes
KillMode=process
# Long enough to read 8 GiB of images twice from a disk that does 20 MB/s.
TimeoutStartSec=1800
# The shims started here stay, and a container that starts again in a restored pod gets its limits
# from them. These are the lines of k3s's own unit.
LimitNOFILE=1048576
LimitNPROC=infinity
LimitCORE=infinity
TasksMax=infinity
Delegate=yes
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

// Units returns the two unit files and the drop-in for k3s, by path below the unit folder.
func Units() map[string]string {
	return map[string]string{
		"kernel-swap-hold.service":       strings.ReplaceAll(holdUnit, "BINARY", Program),
		"kernel-swap-boot.service":       strings.ReplaceAll(bootUnit, "BINARY", Program),
		"k3s.service.d/kernel-swap.conf": strings.ReplaceAll(k3sDropIn, "BINARY", Program),
	}
}
