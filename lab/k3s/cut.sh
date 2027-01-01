#!/bin/bash
# One power cut in the middle of a swap. Always adds a row to results/cuts.csv.
# usage: cut.sh <step> [delay s]   the machine must run (node.sh done, tool installed). ARGS: how to start it again, for example "aarch64 4 3072"
# Steps are the names in docs/CODE.md. The step "killed-<step>" cuts no power: the program that restores the pods is killed with -9 there, and the machine has to restart by itself.
# The step "failed-<step>" kills CRIU there: one container cannot be restored. The tool has to stop all others, and k3s starts the pods anew without another boot.
# The step "after" cuts 20 s after a finished swap, while the database is written to again.
# The step "wrote-<step>", with nudge or mark-done, stops the tool there for 20 s: the traffic is open, the images are still on disk, and the database moves on.
# The power goes 12 s after the step began, or after [delay s]. A second restore of those images would lose what was committed in between.
set -u
R=$(cd "$(dirname "$0")/../.." && pwd); step=$1; delay=${2:-0}; vm=$R/lab/vm.sh; H=${GUEST:?}; RAW=${RAW:-$R/results/raw-cuts}; CSV=${CSV:-$R/results/cuts.csv}; read -ra args <<< "${ARGS:?}"
at=; case $step in wrote-nudge|wrote-mark-done) at=${step#wrote-}; [ "$delay" != 0 ] || delay=12;; wrote-*) echo "$step: only nudge or mark-done lie between open and delete" >&2; exit 2;; esac
PY=/opt/homebrew/bin/python3; [ -x "$PY" ] || PY=python3; now() { "$PY" -c 'import time; print(time.time())'; }; run=$(od -An -N8 -tx1 /dev/urandom | tr -d ' \n'); export KS_RUN=$run; mark() { jq -c --arg r "$run" '. + {run: $r}'; }      # in the files of this run, so that the judge can see a mix of two
facts() { timeout 20 "$vm" ssh 'bash /root/facts.sh' 2>/dev/null | mark; }
A=${args[0]}; i=1; while [ -e "$RAW/$A-$step-$delay-$i" ]; do i=$((i+1)); done; O=$RAW/$A-$step-$delay-$i; mkdir -p "$O"
# The run before may have just ended, and some pods call themselves ready only after half a minute. Not being calm after 3 minutes is for the judge to say.
$vm ssh 'for _ in $(seq 1 90); do bash /root/facts.sh | jq -e "all(.pods[]; .ready)" > /dev/null && break; sleep 2; done'
facts > "$O/before.json"; "$PY" -I "$R/lab/k3s/commits.py" write "$H" "$O/confirmed.json" "$O/stop" > "$O/writer.txt" 2>&1 & writer=$!; sleep "${WARM:-6}"      # some commits before the swap begins
K=$($vm ssh 'case $(uname -r) in 7.2.*) ls /lib/modules | grep ^7.3;; *) ls /lib/modules | grep ^7.2;; esac' | head -1)
word="kernel-swap: step $step"; [ "$step" = after ] && { word="kernel-swap: step delete"; delay=20; }
kill=; later=$delay; pid=$R/vm/pid; stays=false; case $step in killed-*|failed-*) kill=${step#*-}; who=kernel-swap; [ "${step%%-*}" = failed ] && { who=criu; stays=true; }
  pid=-; word="kill9: $who killed at step $kill"; $vm ssh "bash /root/kill9.sh boot $kill $delay $who"; later=0;; esac
if [ -n "$at" ]; then
  word="kernel-swap: step $at"; $vm ssh "bash /root/kill9.sh boot $at 20 pause"
  seen() { "$PY" -I "$R/lab/k3s/watch.py" "$R/vm/serial.log" - "kernel-swap: step $1" "$2" 240 > /dev/null 2> "$O/watch.$1"; }
  # From the jump to "open" the traffic is closed: the writer's count then is the one it had when the pods were paused.
  seen jump 0 && cat "$O/confirmed.json" > "$O/paused.txt" &
  seen "$at" 1 && timeout 8 "$vm" ssh 'find /var/lib/kernel-swap -name "*.img" | wc -l' > "$O/images.txt" 2> /dev/null &
  until grep -qs watching "$O/watch.jump" && grep -qs watching "$O/watch.$at"; do sleep .05; done
fi
"$PY" -I "$R/lab/k3s/watch.py" "$R/vm/serial.log" "$pid" "$word" "$later" 240 > "$O/cut.txt" 2> "$O/watch.err" & w=$!; until grep -q watching "$O/watch.err"; do sleep .05; done
$vm ssh "nohup kernel-swap swap --to $K >/root/swap.out 2>&1 </dev/null &"; wait $w; cut=$(cat "$O/cut.txt"); { echo "run $run"; cat "$R/vm/serial.log"; } > "$O/console-before.txt"
kill $writer 2>/dev/null; wait       # what it noted is whole at any moment, so it can be stopped at any moment
# The killed process may still hold the disk or the network card for a moment. So press the button again until QEMU runs, for about 10 s. Whether the machine then boots is not helped by that.
start=$(now); if [ -n "$cut" ] && [ -z "$kill" ]; then $vm stop > /dev/null 2>&1; : > "$O/start.txt"
  for n in $(seq 1 200); do start=$(now); $vm start "${args[@]}" >> "$O/start.txt" 2>&1 && break; echo "try $n ended with $?" >> "$O/start.txt"; sleep .05; done; fi
old=$(jq -r .boot "$O/before.json"); ids=$(jq -c '[.pods[].containers[][0]]' "$O/before.json")
for n in $(seq 1 240); do sleep 1; facts > "$O/after.json" || continue      # an old container among them never goes away, so do not wait for that: the judge will say it
  jq -e --arg b "$old" --argjson ids "$ids" '.boot != $b and .dns == "10.43.0.1" and .web == "404" and (.rules | length > 0) and (.pods | length == 9 and all(.ready)) and ([.pods[].containers[][0]] - $ids | length) == ([.pods[].containers[]] | length)' "$O/after.json" >/dev/null && break; done
ready=$(now); more=
count() { local n; n=$(jq -r 'if type == "object" then .confirmed else . end' "$1" 2> /dev/null); case $n in ''|*[!0-9]*) echo null;; *) echo "$n";; esac; }      # a number, or null
[ -z "$at" ] || more=", \"wrote\": {\"paused\": $(count "$O/paused.txt"), \"at_cut\": $(count "$O/confirmed.json"), \"images\": $(count "$O/images.txt")}"
echo "{\"cut\": ${cut:-null}, \"start\": $start, \"ready\": $ready, \"stays\": $stays, \"cpus\": \"0-$((${args[1]:?} - 1))\"$more}" | mark > "$O/marks.json"
$vm ssh 'bash /root/left.sh' 2> "$O/left.err" | mark > "$O/left.json"; "$PY" -I "$R/lab/k3s/commits.py" check "$H" "$O/confirmed.json" "$O/db.json" > "$O/db.txt" 2>&1
$vm ssh 'cat /var/lib/kernel-swap-log/log.txt | tail -80; journalctl -b --no-pager -o short-monotonic -u kernel-swap-boot -u kernel-swap-hold | tail -40' > "$O/guest.txt" 2>&1; echo "run ${GITHUB_RUN_ID:-local}" > "$O/host.txt"
"$PY" -I "$R/lab/k3s/cutjudge.py" "$O" "$(basename "$O")" "$step" "$delay" "$CSV"
