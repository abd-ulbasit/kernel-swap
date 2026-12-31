#!/bin/bash
# Does a bare "sync; kexec -e" on a busy disk come back? Adds a row to plain.csv. A machine that hangs is stopped hard and started again.
# usage: plain.sh   ARGS: how to start it again, for example "x86_64 4 8192"
set -u; R=$(cd "$(dirname "$0")/../.." && pwd); vm=$R/lab/vm.sh; CSV=${CSV:?}; RAW=${RAW:?}; read -ra args <<< "${ARGS:?}"; WAIT=${WAIT:-90}
i=1; while [ -e "$RAW/${args[0]}-plain-$i" ]; do i=$((i+1)); done; O=$RAW/${args[0]}-plain-$i; mkdir -p "$O"
b=$($vm ssh cat /proc/sys/kernel/random/boot_id); $vm ssh 'nohup bash /root/busy.sh jump >/root/busy.out 2>&1 </dev/null &'
if $vm waitup "$b" "$WAIT" > /dev/null 2>&1; then got="came back"; else got="hangs, waited $WAIT s"; $vm mon info registers -a | tr -d '\r' | grep -aE '^CPU#|PC=|RIP=|HLT=' > "$O/cpus.txt"; fi
tail -40 "$R/vm/serial.log" | tr -d '\r' > "$O/console.txt"; grep -q 'busy: jump' "$O/console.txt" "$R/vm/serial.log" || got="the test did not jump"
[ -f "$CSV" ] || echo "run,result" > "$CSV"; echo "$(basename "$O"),\"$got\"" >> "$CSV"
if [ "$got" != "came back" ]; then $vm stop > /dev/null 2>&1; $vm start "${args[@]}" > "$O/start.txt" 2>&1; $vm waitup "$b" 120 > /dev/null; fi
[ "$got" != "the test did not jump" ]
