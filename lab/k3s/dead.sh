#!/bin/bash
# One swap on a node whose disk with the images and the log stops answering at a step before the jump, watched from outside. Always adds a row to dead.csv.
# usage: dead.sh <version> <seal|jump> <dead|slow>      the version is only written down
# dead: the disk comes back 30 s after the pods answered again, at the latest after HOLD s. So it is seen whether the pods go on without it, and whether what was given up does harm when it is back.
# timeouts.json: how many connections the kernel ended in each pod because nobody answered. Go programs do that after 150 s, and then a broken connection is no fault of the tool.
# PATIENCE: the pods stand still for minutes here, so clients and programs with a shorter limit of their own would give up, and that would look like a fault of the tool. The node was set up with the same word.
# slow: it answers for a moment every 90 s. The tool must wait for that. It is killed when it begins the jump, because the new kernel would not know this disk, and then k3s is started as a person would.
set -u
R=$(cd "$(dirname "$0")/../.." && pwd); version=$1 step=$2 what=$3; vm=${VM:-$R/lab/vm.sh}; H=${GUEST:?}; RAW=${RAW:?}; CSV=${CSV:?}; HOLD=${HOLD:-360} PAUSE=${PAUSE:-2}
PY=/opt/homebrew/bin/python3; [ -x "$PY" ] || PY=python3; now() { "$PY" -c 'import time; print(time.time())'; }
i=1; while [ -e "$RAW/$what-$step-$i" ]; do i=$((i+1)); done; O=$RAW/$what-$step-$i; mkdir -p "$O"
export RUN_ID; RUN_ID=$(od -An -N8 -tx1 /dev/urandom | tr -d ' \n'); mark() { jq -c --arg r "$RUN_ID" '. + {run: $r}'; }
facts() { timeout 20 "$vm" ssh 'bash /root/facts.sh' 2>/dev/null | mark; }
row() { touch "$O/stop"; wait; rm -f "$O/stop"
  timeout 60 "$vm" ssh 'cat /root/swap.out; echo == log; cat /var/lib/kernel-swap-log/log.txt; echo == check; kernel-swap check | tail -5; echo == k3s; journalctl -b -o short-monotonic --no-pager -u k3s | tail -30; echo == ended
  k3s kubectl get pods -A -o json | jq -r ".items[] | .metadata as \$m | .status.containerStatuses[]? | select(.restartCount > 0) | \"\(\$m.namespace) \(\$m.name) \(.name)\"" | while read -r n p c; do echo "-- $p $c"; k3s kubectl -n "$n" logs --previous --tail=5 -c "$c" "$p"; done' > "$O/guest.txt" 2>&1; cp "$R/vm/serial.log" "$O/console.txt"; echo "run ${GITHUB_RUN_ID:-local}" > "$O/host.txt"
  "$PY" -I "$R/lab/k3s/deadjudge.py" "$O" "$version" "$CSV"; exit $?; }
# After a disk that did not answer, only a normal reboot is safe, and the tool says so.
old='[]'
if $vm ssh 'test -e /run/kernel-swap/write-error'; then old=$(facts | jq -c '[.pods[].containers[][0]]'); b=$($vm ssh cat /proc/sys/kernel/random/boot_id); $vm ssh 'nohup systemctl reboot > /dev/null 2>&1 &'; "$vm" waitup "$b" 180 > /dev/null || row; fi
$vm ssh 'bash /root/dead.sh disk' > "$O/disk.txt" 2>&1 || row
# After a reboot the API repeats the old status at first, and every pod looks ready. So there every container must also be a new one. If it is never calm, the judge says so.
for _ in $(seq 1 "${CALM:-120}"); do facts > "$O/before.json"
  jq -e --argjson old "${old:-[]}" '(.pods | length == 9 and all(.ready)) and .dns == "10.43.0.1" and .web == "404" and ([.pods[].containers[][0]] | length == (. - $old | length))' "$O/before.json" > /dev/null && break; sleep "$PAUSE"; done
ended() { timeout 20 "$vm" ssh 'bash /root/timeouts.sh' 2> /dev/null || echo null; }
ended=$(ended); jq -n --argjson b "$ended" '{before: $b}' | mark > "$O/timeouts.json"
PATIENCE=900 "$PY" -I "$R/lab/k3s/clients.py" "$H" "$O/stop" 1200 > "$O/clients.json" 2> "$O/clients.err" & sleep "${WARM:-8}"
K=$($vm ssh 'case $(uname -r) in 7.2.*) ls /lib/modules | grep ^7.3;; *) ls /lib/modules | grep ^7.2;; esac' | head -1)
$vm ssh "systemd-run -q --unit=dead --collect bash /root/dead.sh at $step $what" || row
[ "$what" != slow ] || $vm ssh 'systemd-run -q --unit=kill9 --collect bash /root/kill9.sh now jump' || row
seen() { "$PY" -I "$R/lab/k3s/watch.py" "$R/vm/serial.log" - "$1" 0 "$2" 2> "$O/watch.err"; }
seen "dead: the disk answers no more" 240 > "$O/dead.txt" & w=$!; until grep -q watching "$O/watch.err"; do sleep .05; done
$vm ssh "nohup kernel-swap swap --to $K > /root/swap.out 2>&1 < /dev/null &"; wait $w; dead=$(cat "$O/dead.txt"); [ -n "$dead" ] || { echo '{}' | mark > "$O/marks.json"; row; }
answers() { for _ in 1 2 3; do curl -s -m 1 -o /dev/null "http://$H:31198/healthz" || return 1; done; }
end=$(( $(date +%s) + HOLD )); k3s=
if [ "$what" = dead ]; then
  while [ "$(date +%s)" -lt $end ]; do answers && { sleep 30; break; }; sleep 1; done
  k3s=$(timeout 20 "$vm" ssh 'systemctl is-active k3s')
  for _ in $(seq 1 60); do back=$(now); timeout 20 "$vm" ssh 'bash /root/dead.sh back' && break; sleep 2; done      # while everything is frozen nobody can log in
else
  for _ in $(seq 1 420); do $vm ssh 'systemctl -q is-active kill9' || break; sleep 1; done; back=$(now); $vm ssh 'systemctl start k3s'
fi
for _ in $(seq 1 240); do sleep 1; facts > "$O/after.json" || continue; jq -e '.pods | length == 9 and all(.ready)' "$O/after.json" > /dev/null && [ "$($vm ssh 'systemctl is-active k3s')" = active ] && break; done
ready=$(now); sleep "${SETTLE:-120}"; facts > "$O/after.json"; $vm ssh 'bash /root/left.sh' 2> /dev/null | mark > "$O/left.json"
jq -n --argjson b "$ended" --argjson a "$(ended)" '{before: $b, after: $a}' | mark > "$O/timeouts.json"
jq -n --argjson d "$dead" --argjson b "$back" --argjson r "$ready" --arg k "$k3s" --arg s "$step" --arg w "$what" '{dead: $d, back: $b, ready: $r, k3s: $k, step: $s, what: $w}' | mark > "$O/marks.json"; row
