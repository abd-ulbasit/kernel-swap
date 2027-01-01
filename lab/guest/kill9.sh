#!/bin/bash
# In the guest: kills kernel-swap with -9 when it begins a step, as the kernel does when memory runs out. It cannot clean up after itself then.
# Or it kills CRIU in that step, to see what the tool does when one pod cannot be saved or restored.
# Or it stops the tool for <delay> seconds and lets it go on, as if another pod of many GiB came back in that time.
# usage: kill9.sh now <step> [delay s] [criu|pause]    waits for the step in this kernel, before the jump
#        kill9.sh boot <step> [delay s] [criu|pause]   does the same once in the next boot, for the steps of the restore
set -u; step=$2; delay=${3:-0}; who=${4:-kernel-swap}; log=/var/lib/kernel-swap-log/log.txt; unit=/etc/systemd/system/kill9.service
link=/etc/systemd/system/sysinit.target.wants/kill9.service        # "enable" makes it. While it is there, systemd never forgets the unit, and a later "now" cannot start
case $1 in
now) for _ in $(seq 1 12000); do
       if [ "$who" = pause ]; then tail -n1 "$log" 2>/dev/null | grep -q " step $step\$" && pkill -STOP -x kernel-swap && { sleep "$delay"; pkill -CONT -x kernel-swap; echo "<3>kill9: kernel-swap paused at step $step for $delay s" > /dev/kmsg; exit 0; }
       elif tail -n1 "$log" 2>/dev/null | grep -q " step $step\$" && sleep "$delay" && pkill -9 -x "$who"; then echo "<3>kill9: $who killed at step $step" > /dev/kmsg; exit 0; fi; sleep .01
     done; echo "<3>kill9: the step $step never came" > /dev/kmsg; exit 1;;
boot) printf '[Unit]\nDefaultDependencies=no\nAfter=local-fs.target\nBefore=kernel-swap-boot.service\n[Service]\nExecStartPre=/bin/rm -f %s %s\nExecStartPre=/bin/sync\nExecStart=/bin/bash /root/kill9.sh now %s %s %s\n[Install]\nWantedBy=sysinit.target\n' "$unit" "$link" "$step" "$delay" "$who" > "$unit"
     systemctl daemon-reload && systemctl -q enable kill9.service && sync;;
*) exit 2;;
esac
