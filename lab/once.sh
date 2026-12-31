#!/bin/bash
# One measured swap on the running machine. Keeps every raw file and always adds one row to results/runs.csv,
# also when the machine is silent: a run that vanishes would make the table look better than it is.
# usage: once.sh <label> <arch> <cpus> <pod MiB> <mode> [private|shared] [max seconds]
set -u
R=$(cd "$(dirname "$0")/.." && pwd); L=$1 A=$2 N=$3 MB=$4 MODE=$5 KIND=${6:-private} MAX=${7:-150}; vm=$R/lab/vm.sh
PY=/opt/homebrew/bin/python3; [ -x "$PY" ] || PY=python3
i=1; while [ -e "$R/results/raw/$L-$i" ]; do i=$((i+1)); done; O=$R/results/raw/$L-$i; mkdir -p "$O"
row() { "$PY" -I "$R/lab/phases.py" "$O" "$L-$i" "$A" "$N" "$MB" "$MODE" "$KIND" "${CSV:-$R/results/runs.csv}"; exit; }
B=$($vm ssh cat /proc/sys/kernel/random/boot_id) || row
$vm ssh "pkill -9 -f '[h]older.py'; for i in \$(seq 1 40); do ss -ltn | grep -q :7300 || break; sleep .2; done; cd /root; setsid python3 -I holder.py 7300 $MB $KIND </dev/null >holder.log 2>&1 & for i in \$(seq 1 600); do grep -q ready /root/holder.log 2>/dev/null && break; sleep .3; done; cat /root/holder.log" > "$O/holder.txt" 2>&1
K=$($vm ssh 'case $(uname -r) in 7.2.*) ls /lib/modules | grep ^7.3;; *) ls /lib/modules | grep ^7.2;; esac' | head -1)
from=$(wc -l < "$R/vm/serial.log"); "$PY" -I "$R/lab/client.py" 7300 5 "$MAX" > "$O/client.txt" 2> "$O/client.err" & C=$!
for i2 in $(seq 1 300); do grep -q connected "$O/client.err" && break; kill -0 $C 2>/dev/null || break; sleep .2; done; sleep 1
$vm ssh "EXTRA='${EXTRA:-}' setsid bash /root/swap.sh $MODE $K </dev/null >/root/swap.out 2>&1 &"
wait $C; { uptime; sysctl vm.swapusage 2>/dev/null; } > "$O/host.txt"; $vm waitup "$B" 20 > "$O/bootid.txt" 2>&1; tail -n +"$((from+1))" "$R/vm/serial.log" > "$O/serial.txt"
$vm ssh 'cat /root/swap.out /root/swap.log; echo "-- criu stats"; crit show /root/img/full/stats-dump 2>/dev/null | tr -d " \n"; crit show /root/img/full/stats-restore 2>/dev/null | tr -d " \n"; echo; echo "-- kernel $(uname -r) online $(cat /sys/devices/system/cpu/online)"; grep -h -E "Error|Warn" /root/img/full/*.log | head -20' > "$O/guest.txt" 2>&1
row
