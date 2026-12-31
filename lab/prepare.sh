#!/bin/bash
# Creates and provisions a throwaway machine. usage: prepare.sh <arch> <cpus> <MiB>
# The setup runs as a service in the guest, so a dropped connection cannot stop it half way.
set -eu
R=$(cd "$(dirname "$0")/.." && pwd); vm=$R/lab/vm.sh; log=$R/vm/provision-$1.log
$vm new "$1"; $vm start "$1" "$2" "$3"; b=$($vm waitup "" "${BOOTWAIT:-180}"); $vm put "$R/lab/provision.sh"
$vm ssh 'systemd-run -q --unit=prov --collect sh -c "bash /root/provision.sh > /root/provision.log 2>&1; echo EXIT \$? >> /root/provision.log"'
until $vm ssh 'grep -q "^EXIT " /root/provision.log' 2>/dev/null; do sleep 5; done; $vm get /root/provision.log "$log"
grep -q '^EXIT 0$' "$log" || { tail -30 "$log"; exit 1; }; tail -14 "$log"
$vm put "$R"/lab/guest/*; $vm ssh bash /root/units.sh
$vm ssh 'nohup sh -c "sleep 1; systemctl reboot" >/dev/null 2>&1 &'; $vm waitup "$b" "${BOOTWAIT:-180}"; $vm ssh 'uname -r; nproc; cat /proc/cmdline'; $vm ssh 'sync; poweroff' || true
for i in $(seq 1 120); do [ "$($vm state)" = "not running" ] && break; sleep .5; done; $vm stop
