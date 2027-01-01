#!/bin/bash
# One power cut in the middle of a swap. Always adds a row to results/cuts.csv.
# usage: cut.sh <step> [delay s]   the machine must run (node.sh done, tool installed). ARGS: how to start it again, for example "aarch64 4 3072"
# Steps are the names in docs/CODE.md. The step "killed-<step>" cuts no power: the program that restores the pods is killed with -9 there, and the machine has to restart by itself.
# The step "failed-<step>" kills CRIU there: one container cannot be restored. The tool has to stop all others, and k3s starts the pods anew without another boot.
# The step "after" cuts 20 s after a finished swap, while the database is written to again.
set -u
R=$(cd "$(dirname "$0")/../.." && pwd); step=$1; delay=${2:-0}; vm=$R/lab/vm.sh; H=${GUEST:?}; RAW=${RAW:-$R/results/raw-cuts}; CSV=${CSV:-$R/results/cuts.csv}; read -ra args <<< "${ARGS:?}"
PY=/opt/homebrew/bin/python3; [ -x "$PY" ] || PY=python3; now() { "$PY" -c 'import time; print(time.time())'; }; facts() { timeout 20 "$vm" ssh 'bash /root/facts.sh' 2>/dev/null; }
A=${args[0]}; i=1; while [ -e "$RAW/$A-$step-$delay-$i" ]; do i=$((i+1)); done; O=$RAW/$A-$step-$delay-$i; mkdir -p "$O"
# The run before may have just ended, and some pods call themselves ready only after half a minute. Not being calm after 3 minutes is for the judge to say.
$vm ssh 'for _ in $(seq 1 90); do bash /root/facts.sh | jq -e "all(.pods[]; .ready)" > /dev/null && break; sleep 2; done'
facts > "$O/before.json"; "$PY" -I "$R/lab/k3s/commits.py" write "$H" "$O/confirmed.json" "$O/stop" > "$O/writer.txt" 2>&1 & writer=$!; sleep 6
K=$($vm ssh 'case $(uname -r) in 7.2.*) ls /lib/modules | grep ^7.3;; *) ls /lib/modules | grep ^7.2;; esac' | head -1)
word="kernel-swap: step $step"; [ "$step" = after ] && { word="kernel-swap: step delete"; delay=20; }
kill=; later=$delay; pid=$R/vm/pid; stays=false; case $step in killed-*|failed-*) kill=${step#*-}; who=kernel-swap; [ "${step%%-*}" = failed ] && { who=criu; stays=true; }
  pid=-; word="kill9: $who killed at step $kill"; $vm ssh "bash /root/kill9.sh boot $kill $delay $who"; later=0;; esac
"$PY" -I "$R/lab/k3s/watch.py" "$R/vm/serial.log" "$pid" "$word" "$later" 240 > "$O/cut.txt" 2> "$O/watch.err" & w=$!; until grep -q watching "$O/watch.err"; do sleep .05; done
$vm ssh "nohup kernel-swap swap --to $K >/root/swap.out 2>&1 </dev/null &"; wait $w; cut=$(cat "$O/cut.txt"); cp "$R/vm/serial.log" "$O/console-before.txt"
kill $writer 2>/dev/null; wait       # what it noted is whole at any moment, so it can be stopped at any moment
if [ -n "$cut" ] && [ -z "$kill" ]; then $vm stop > /dev/null 2>&1; start=$(now); $vm start "${args[@]}" > "$O/start.txt" 2>&1; else start=$(now); fi
old=$(jq -r .boot "$O/before.json"); ids=$(jq -c '[.pods[].containers[][0]]' "$O/before.json")
for n in $(seq 1 240); do sleep 1; facts > "$O/after.json" || continue      # an old container among them never goes away, so do not wait for that: the judge will say it
  jq -e --arg b "$old" --argjson ids "$ids" '.boot != $b and (.pods | length == 9 and all(.ready)) and ([.pods[].containers[][0]] - $ids | length) == ([.pods[].containers[]] | length)' "$O/after.json" >/dev/null && break; done
echo "{\"cut\": ${cut:-null}, \"start\": $start, \"ready\": $(now), \"stays\": $stays}" > "$O/marks.json"
$vm ssh 'bash /root/left.sh' > "$O/left.json" 2> "$O/left.err"; "$PY" -I "$R/lab/k3s/commits.py" check "$H" "$O/confirmed.json" "$O/db.json" > "$O/db.txt" 2>&1
$vm ssh 'cat /var/lib/kernel-swap-log/log.txt | tail -80; journalctl -b --no-pager -o short-monotonic -u kernel-swap-boot -u kernel-swap-hold | tail -40' > "$O/guest.txt" 2>&1; echo "run ${GITHUB_RUN_ID:-local}" > "$O/host.txt"
"$PY" -I "$R/lab/k3s/cutjudge.py" "$O" "$(basename "$O")" "$step" "$delay" "$CSV"
