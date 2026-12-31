#!/bin/bash
# In the guest: kills kernel-swap with -9 when it begins a step, as the kernel does when memory runs out. It cannot clean up after itself then.
# usage: kill9.sh now <step> [delay s]    waits for the step in this kernel, before the jump
#        kill9.sh boot <step> [delay s]   does the same once in the next boot, for the steps of the restore
set -u; step=$2; delay=${3:-0}; log=/var/lib/kernel-swap-log/log.txt; unit=/etc/systemd/system/kill9.service
case $1 in
now) for _ in $(seq 1 12000); do
       if tail -n1 "$log" 2>/dev/null | grep -q " step $step\$" && sleep "$delay" && pkill -9 -x kernel-swap; then echo "<3>kill9: kernel-swap killed at step $step" > /dev/kmsg; exit 0; fi; sleep .01
     done; echo "<3>kill9: the step $step never came" > /dev/kmsg; exit 1;;
boot) printf '[Unit]\nDefaultDependencies=no\nAfter=local-fs.target\nBefore=kernel-swap-boot.service\n[Service]\nExecStartPre=/bin/rm -f %s\nExecStart=/bin/bash /root/kill9.sh now %s %s\n[Install]\nWantedBy=sysinit.target\n' "$unit" "$step" "$delay" > "$unit"
     systemctl daemon-reload && systemctl -q enable kill9.service && sync;;
*) exit 2;;
esac
