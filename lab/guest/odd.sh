#!/bin/bash
# In the guest: pods with something unusual, before and after a swap. lab/k3s/odd.sh calls it. One line for each container, "ok" or "BAD".
# usage: odd.sh up [name] | look | down     a name is a label in odd.yaml, such as semaphore. Without one all are made
set -u; K=${K:-k3s kubectl}; D=${D:-/root}; LOG=${LOG:-/var/lib/kernel-swap-log/log.txt}; bad=0
ids() { $K get pods -l odd -o json | jq -r '.items[] | .metadata.name as $p | .status.containerStatuses[] | [$p, .name, .containerID, .restartCount, .ready] | @tsv'; }
make() { $K apply -l "odd$1" -f "$D/odd.yaml" && $K wait --for=condition=Ready pod -l "odd$1" --timeout=900s > /dev/null; }
lowest() { ids | grep ^odd-semaphore | sort -t $'\t' -k3 | head -1 | cut -f2; }
case $1 in
up) $K create configmap odd --from-file="$D/odd.py" --dry-run=client -o yaml | $K apply -f - > /dev/null
    if [ -n "${2:-}" ]; then make "=$2"; else make ",odd!=range"; fi || exit 1
    # The container with the lowest ID brings the semaphore back. Only if that is a helper does the order matter, so make the pod again until it is one.
    while [ "$(lowest)" = app ]; do $K delete pod odd-semaphore --now > /dev/null 2>&1; make =semaphore || exit 1; done
    sleep 3; ids > "$D/odd-before.txt"; cat "$D/odd-before.txt"; uname -r > "$D/odd-kernel.txt";;
look) says=$(jq -r .Outcome /var/lib/kernel-swap-log/result.json); [ "$says" = ok ] && echo "ok   the tool says ok" || { echo "BAD  the tool says $says"; bad=1; }
    [ "$(uname -r)" != "$(cat "$D/odd-kernel.txt")" ] && echo "ok   another kernel, $(uname -r)" || { echo "BAD  still the same kernel"; bad=1; }
    ids > "$D/odd-after.txt"
    while IFS=$'\t' read -r pod name id restarts _; do
      line=$($K logs "$pod" -c "$name" --tail=1 2>&1)
      if [ "$pod" = odd-once ]; then                  # it ended while k3s was away, and then k3s loses its last lines, also without a swap. So ask the tool
        end=$(tac "$LOG" | sed "/step early-hold/q" | grep -o "$pod/container/$name ended by itself after it was restored")
        [ -n "$end" ] && echo "ok   $end" || { echo "BAD  $pod: no word of it in the tool's log since the last jump"; bad=1; }; continue; fi
      if grep -qP "^$pod\t$name\t$id\t$restarts\ttrue$" "$D/odd-after.txt" && [[ $line == *" $(uname -r) ok" ]]; then echo "ok   $pod $name: $line"
      else echo "BAD  $pod $name: now $(grep -P "^$pod\t$name\t" "$D/odd-after.txt" | cut -f3-), says ${line:0:300}"; bad=1; fi
    done < "$D/odd-before.txt"; [ -s "$D/odd-before.txt" ] || { echo "BAD  no odd pod"; bad=1; };;
down) $K delete pod -l odd --now > /dev/null 2>&1; $K delete configmap odd > /dev/null 2>&1; rm -f "$D"/odd-before.txt "$D"/odd-after.txt "$D"/odd-kernel.txt;;
*) exit 2;;
esac
exit $bad
