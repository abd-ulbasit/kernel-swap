#!/bin/bash
# In the guest: kills kernel-swap with -9 when it begins a step, as the kernel does when memory runs out. It cannot clean up after itself then.
# Or it kills CRIU in that step, to see what the tool does when one pod cannot be saved or restored.
# usage: kill9.sh now <step> [delay s] [criu]    waits for the step in this kernel, before the jump
#        kill9.sh boot <step> [delay s] [criu]   does the same once in the next boot, for the steps of the restore
set -u; step=$2; delay=${3:-0}; who=${4:-kernel-swap}; log=/var/lib/kernel-swap-log/log.txt; unit=/etc/systemd/system/kill9.service
case $1 in
now) for _ in $(seq 1 12000); do
       if tail -n1 "$log" 2>/dev/null | grep -q " step $step\$" && sleep "$delay" && pkill -9 -x "$who"; then echo "<3>kill9: $who killed at step $step" > /dev/kmsg; exit 0; fi; sleep .01
     done; echo "<3>kill9: the step $step never came" > /dev/kmsg; exit 1;;
boot) printf '[Unit]\nDefaultDependencies=no\nAfter=local-fs.target\nBefore=kernel-swap-boot.service\n[Service]\nExecStartPre=/bin/rm -f %s\nExecStart=/bin/bash /root/kill9.sh now %s %s %s\n[Install]\nWantedBy=sysinit.target\n' "$unit" "$step" "$delay" "$who" > "$unit"
     systemctl daemon-reload && systemctl -q enable kill9.service && sync;;
*) exit 2;;
esac
