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
TimeoutStartSec=900
ExecStart=BINARY boot

[Install]
WantedBy=multi-user.target
`

// Units returns the two unit files, by file name, for the program at path binary.
func Units(binary string) map[string]string {
	// systemd reads % as the start of a specifier and splits ExecStart at spaces.
	word := strings.ReplaceAll(binary, "%", "%%")
	if strings.ContainsAny(word, " \t\n\"'\\;") {
		word = strconv.Quote(word)
	}
	return map[string]string{
		"kernel-swap-hold.service": strings.ReplaceAll(holdUnit, "BINARY", word),
		"kernel-swap-boot.service": strings.ReplaceAll(bootUnit, "BINARY", word),
	}
}
