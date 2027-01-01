#!/bin/bash
# In the guest: pods with something unusual, before and after a swap. lab/k3s/odd.sh calls it. One line for each container, "ok" or "BAD".
# usage: odd.sh up [name] | look | down     a name is a label in odd.yaml, such as semaphore. Without one all are made
set -u; K=${K:-k3s kubectl}; D=${D:-/root}; LOG=${LOG:-/var/lib/kernel-swap-log/log.txt}; bad=0
ids() { $K get pods -l odd -o json | jq -r '.items[] | .metadata.name as $p | .status.containerStatuses[] | [$p, .name, .containerID, .restartCount, .ready] | @tsv'; }
make() { $K apply -l "odd$1" -f "$D/odd.yaml" && $K wait --for=condition=Ready pod -l "odd$1" --timeout=900s > /dev/null; }
lowest() { ids | grep ^odd-semaphore | sort -t $'\t' -k3 | head -1 | cut -f2; }
# why the two do not talk: is it the name, the Service, or the way to the other pod?
why() { $K get pods,endpointslices -l odd=talk -o wide; $K get endpointslices -l kubernetes.io/service-name=odd-talk; for p in a b; do echo "-- $p"; $K logs "odd-talk-$p" --tail=8; done
  $K exec odd-talk-b -- sh -c 'cat /etc/resolv.conf; time nslookup odd-talk; time nslookup odd-talk.default.svc.cluster.local; netstat -tn' 2>&1; $K logs -n kube-system deploy/coredns --tail=8; conntrack -L 2>/dev/null | grep "port=\(53\|7400\)" | head -8; }
case $1 in
up) $K create configmap odd --from-file="$D/odd.py" --dry-run=client -o yaml | $K apply -f - > /dev/null
    if [ -n "${2:-}" ]; then make "=$2"; else make ",odd!=range"; fi || exit 1
    # The container with the lowest ID brings the semaphore back. Only if that is a helper does the order matter, so make the pod again until it is one.
    while [ "$(lowest)" = app ]; do $K delete pod odd-semaphore --now > /dev/null 2>&1; make "=semaphore" || exit 1; done
    # The two that talk count only once they are connected, and the first try may be lost while the Service is new.
    for p in $($K get pods -l odd=talk -o name); do for _ in $(seq 1 90); do $K logs "$p" 2>/dev/null | grep -q " ok$" && break; sleep 1; done; $K logs "$p" | grep -q " ok$" || { echo "BAD  $p does not talk"; why; exit 1; }; done
    sleep 3; ids > "$D/odd-before.txt"; cat "$D/odd-before.txt"; uname -r > "$D/odd-kernel.txt";;
look) says=$(jq -r .Outcome /var/lib/kernel-swap-log/result.json); [[ $says = ok || $says = "ok, but 1 of the programs ended right after the restore" ]] && echo "ok   the tool says $says" || { echo "BAD  the tool says $says"; bad=1; }
    [ "$(uname -r)" != "$(cat "$D/odd-kernel.txt")" ] && echo "ok   another kernel, $(uname -r)" || { echo "BAD  still the same kernel"; bad=1; }
    ids > "$D/odd-after.txt"
    while IFS=$'\t' read -r pod name id restarts _; do
      line=$($K logs "$pod" -c "$name" --tail=1 2>&1)
      if [ "$pod" = odd-once ]; then                  # it ended while k3s was away, and then k3s loses its last lines, also without a swap. So ask the tool
        end=$(tac "$LOG" | sed "/step early-hold/q" | grep -o "$pod/container/$name ended by itself after it was restored")
        [ -n "$end" ] && echo "ok   $end" || { echo "BAD  $pod: no word of it in the tool's log since the last jump"; bad=1; }; continue; fi
      # How far the clock of this container is ahead: it goes on from the old kernel, and the kernel knows by how much. Each has its own offset.
      ahead=$(awk '$1 == "boottime" { print $2 + $3 / 1e9 }' "${PROC:-/proc}/$(cat "${TASKS:-/run/k3s/containerd/io.containerd.runtime.v2.task/k8s.io}/${id##*/}/init.pid")/timens_offsets")
      if [ "$pod $name" = "odd-lock taker" ]; then
        # Nobody may run before all are back. They are when the tool wakes them. Older versions of it had no such step, and began to compare then. Both times are rounded.
        ran=$($K logs "$pod" -c "$name" | sed -n 's/^first ran at //p' | tail -1); back=$(awk '/step early-hold$/ { b = "" } /step (wake|compare)$/ && b == "" { b = $1 } END { print b }' "$LOG")
        text="$pod $name ran first at $(awk -v a="$ahead" -v r="$ran" 'BEGIN { printf "%.2f", r - a }') s, and all were back at ${back:-no time} s"
        awk -v a="$ahead" -v r="$ran" -v b="$back" 'BEGIN { exit r == "" || b == "" || r - a + .011 < b }' && echo "ok   $text" || { echo "BAD  $text"; bad=1; }; fi
      if [[ $pod == odd-talk-* ]]; then
        # TCP tries again 3 s after the restore, then after 6 and 12 s more. So no silence may be longer than 3 s from the opening on, however long the
        # restore took. A clock that somebody sets plays no part in this.
        read -r heard silence < <($K logs "$pod" -c "$name" | awk -v t="$(awk -v a="$ahead" '/step open$/ { o = $1 } END { print a + o }' "$LOG")" '/^heard the other at/ && $5 >= t { n++; if ($5 - t > most) most = $5 - t; t = $5 } END { printf "%d %.1f\n", n, most }')
        text="$pod heard the other $heard times after the traffic was open, the longest silence was $silence s"
        awk -v n="$heard" -v s="$silence" 'BEGIN { exit n < 100 || s > 3.3 }' && echo "ok   $text" || { echo "BAD  $text"; bad=1; }; fi
      if grep -qP "^$pod\t$name\t$id\t$restarts\ttrue$" "$D/odd-after.txt" && [[ $line == *" $(uname -r) ok" ]]; then echo "ok   $pod $name: $line"
      else echo "BAD  $pod $name: now $(grep -P "^$pod\t$name\t" "$D/odd-after.txt" | cut -f3-), says ${line:0:300}"; bad=1; fi
    done < "$D/odd-before.txt"; tac "$LOG" | sed "/step early-hold/q" | tac | grep -E "step (containers|wake|compare|open|nudge|mark-done)$|nudge" | sed "s/^/log  /"
    [ -s "$D/odd-before.txt" ] || { echo "BAD  no odd pod"; bad=1; };;
down) $K delete pod,service -l odd --now > /dev/null 2>&1; $K delete configmap odd > /dev/null 2>&1; rm -f "$D"/odd-before.txt "$D"/odd-after.txt "$D"/odd-kernel.txt;;
*) exit 2;;
esac
exit $bad
