#!/bin/bash
# Creates and provisions a throwaway machine. usage: prepare.sh <arch> <cpus> <MiB>
set -eu
R=$(cd "$(dirname "$0")/.." && pwd); vm=$R/lab/vm.sh
$vm new "$1"; $vm start "$1" "$2" "$3"; b=$($vm waitup "" "${BOOTWAIT:-180}")
$vm ssh < "$R/lab/provision.sh" > "$R/vm/provision-$1.log" 2>&1 || { tail -30 "$R/vm/provision-$1.log"; exit 1; }
tail -14 "$R/vm/provision-$1.log"; $vm put "$R"/lab/guest/*; $vm ssh bash /root/units.sh
$vm ssh 'nohup sh -c "sleep 1; systemctl reboot" >/dev/null 2>&1 &'; $vm waitup "$b" "${BOOTWAIT:-180}"; $vm ssh 'uname -r; nproc; cat /proc/cmdline'; $vm ssh 'sync; poweroff' || true
for i in $(seq 1 120); do [ "$($vm state)" = "not running" ] && break; sleep .5; done; $vm stop
