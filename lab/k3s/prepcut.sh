#!/bin/bash
# Does all that `prepare` wrote survive a power cut right after it? Plan and bar: docs/REPAIR-1.md. prepjudge.py says what came of it.
# usage: prepcut.sh <version> <now|later|again> [cuts]   the machine must run and must never have had the tool; /root/kernel-swap is the program. ARGS as in cut.sh.
# now: the power goes when prepare says that it ended well. later: 8 s after that. again: a first prepare was stopped before its sync, a second one ends well, and the power goes.
# The kind given is the one of the first cut, because the first cut of a machine was the bad one. The others follow in turn.
# The program itself is copied and synced by the lab before prepare starts, and it is listed apart. So a loss of the lab cannot look like one of the tool, and the other way round.
set -u; H=$(cd "$(dirname "$0")" && pwd); R=$(cd "$H/../.." && pwd); vm=${VM:-$R/lab/vm.sh}; version=$1; first=$2; cuts=${3:-12}; O=${OUT:-$PWD/out}/prepcut; mkdir -p "$O"; read -ra args <<< "${ARGS:?}"; log=$O/machine.txt
kinds=(now later again); at=-1; for i in 0 1 2; do [ "${kinds[i]}" = "$first" ] && at=$i; done; [ $at -ge 0 ] || { echo "unknown kind '$first'" >&2; exit 2; }
go() { timeout "$1" "$vm" ssh "bash /root/prepcut.sh $2"; }; note() { tee -a "$log"; }
list() { go 60 list > "$O/now.txt" && { head -1 "$O/now.txt"; diff "$O/before.txt" <(tail -n +2 "$O/now.txt") | grep '^[<>]'; true; }; }      # only what is different from the untouched machine
start() { local i; for i in $(seq 1 200); do "$vm" start "${args[@]}" > "$O/start.txt" 2>&1 && return 0; sleep .05; done; cat "$O/start.txt"; return 1; }      # the old process may still hold the disk for a moment
off() { local p; p=$(cat "$R/vm/pid" 2> /dev/null) && { kill -9 "$p" 2> /dev/null; while [ -e "/proc/$p" ]; do sleep .05; done; }; "$vm" stop > /dev/null 2>&1; }
power() { # ends the machine as soon as it has said the word
  local line t; while IFS= read -r line; do echo "$line"; case $line in PREPARED*) t=$(date +%s%N); [ "$kind" = later ] && sleep 8; kill -9 "$(cat "$R/vm/pid")"; echo "cut $(( ($(date +%s%N) - t) / 1000000 )) ms after the word"; return 0;; esac; done; return 1; }
go 60 first && go 60 list | tail -n +2 > "$O/before.txt" && [ -s "$O/before.txt" ] || { echo "the machine does not answer" >&2; exit 1; }
echo "== machine $version $("$vm" ssh 'sha256sum < /root/kernel-swap' | cut -d' ' -f1)" | note
for n in $(seq 1 "$cuts"); do kind=${kinds[(at + n - 1) % 3]}; echo "== $n $kind" | note; { echo "-- start"; list; echo "-- cut"; } | note
  power < <(go 400 "go $kind" 2>&1) | note; cp "$R/vm/serial.raw" "$O/$n-before.console"
  if tail -1 "$log" | grep -q '^cut '; then off; start | note
    if ! "$vm" waitup "" 180 > /dev/null 2>&1; then cp "$R/vm/serial.raw" "$O/$n-silent.console"; off; start | note
      "$vm" waitup "" 180 > /dev/null 2>&1 || { cp "$R/vm/serial.raw" "$O/$n-silent-again.console"; { echo "-- after"; echo SILENT; } | note; break; }; echo "silent once" | note; fi; fi
  { echo "-- after"; list; } | note; cp "$R/vm/serial.raw" "$O/$n-after.console"
  [ "$n" = 1 ] && { go 200 safe; echo "-- whole"; list; } 2>&1 | note; go 60 away 2>&1 | note
done
"$H/prepjudge.py" "$O/prepcut.csv" "$log"; cat "$O/prepcut.csv"; rm -f "$O/now.txt" "$O/start.txt"; [ "$(tail -n +2 "$O/prepcut.csv" | wc -l)" -ge 1 ]
