#!/bin/bash
# Smallest test of the jump itself: no pods, only "does the new kernel start every CPU?".
# usage: cpus.sh <label> <arch> <cpus> <MiB> <runs> [resync]   env QEMU=<other qemu binary>
# "resync" makes stock QEMU reload its registers all through the jump, which hides its CPU bug on Apple's hypervisor.
set -u
R=$(cd "$(dirname "$0")/.." && pwd); L=$1 A=$2 N=$3 M=$4 RUNS=$5 RS=${6:-}; vm=$R/lab/vm.sh; O=$R/results/raw/jump-$L; mkdir -p "$O"
PY=/opt/homebrew/bin/python3; [ -x "$PY" ] || PY=python3
[ -n "${REUSE:-}" ] || $vm start "$A" "$N" "$M" -trace arm_powerctl_set_cpu_on -trace arm_powerctl_set_cpu_off || exit 1; b=$($vm waitup "" "${BOOTWAIT:-90}") || exit 1; good=0
for r in $(seq 1 "$RUNS"); do from=$(wc -l < "$R/vm/serial.log")
  before=$($vm ssh 'echo $(uname -r) online $(cat /sys/devices/system/cpu/online)')
  $vm ssh 'K=$(ls /lib/modules | grep -v "^$(uname -r)$" | head -1); kexec -s -l /boot/vmlinuz-$K --initrd=/boot/initramfs-$K.img --command-line="$(sed "s/BOOT_IMAGE=[^ ]* //" /proc/cmdline)" && sync && (setsid sh -c "sleep .5; kexec -e" >/dev/null 2>&1 &)' || { echo "load failed"; break; }
  [ -n "$RS" ] && { "$PY" -I "$R/lab/resync.py" "$R/vm/mon.sock" 30 > "$O/resync-$r.txt" & }
  t=$(date +%s); n=$($vm waitup "$b" "${BOOTWAIT:-90}" 2>/dev/null) && { b=$n; after=$($vm ssh 'echo $(uname -r) online $(cat /sys/devices/system/cpu/online)'); } || after="NOT BACK, qemu using $(ps -o pcpu= -p "$(cat "$R/vm/pid")")% cpu"
  wait; tail -n +"$((from+1))" "$R/vm/serial.log" > "$O/serial-$r.txt"; echo "$L run $r: $before -> $after ($(( $(date +%s)-t )) s)" | tee -a "$O/summary.txt"
  case $after in NOT*) break;; esac
done; cp "$R/vm/trace.log" "$O/trace.txt"; $vm stop
