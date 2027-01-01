#!/bin/bash
# In the guest: how long does a node need until it knows a new Service, and what happens to a pod that is quicker? No swap here.
# Why: after some swaps two new pods did not find each other for 90 s. This shows that the same happens on a node that was never swapped.
# One line for each thing, "ok" or "BAD". usage: new-service.sh [how many Services]
set -u; K=${K:-k3s kubectl}; PATH=$PATH:/var/lib/rancher/k3s/data/current/bin/aux; ip=10.43.77.77; worst=0; all=
clean() { $K get service -o name | grep -E "/(new-[0-9]+|early)$" | xargs -r $K delete > /dev/null; }
command -v iptables-save > /dev/null || { echo "BAD  no iptables-save"; exit 1; }
trap clean EXIT; clean; echo "kernel $(uname -r), up $(cut -d. -f1 /proc/uptime) s, last swap $(jq -r .When /var/lib/kernel-swap-log/result.json 2> /dev/null || echo never)"
for i in $(seq 1 "${1:-12}"); do
  addr=$($K create service clusterip "new-$i" --tcp=7400:7400 -o json | jq -r .spec.clusterIP); from=$(date +%s%N); ms=none
  for _ in $(seq 1 500); do iptables-save | grep -q -- "$addr/32" && { ms=$((($(date +%s%N) - from) / 1000000)); break; }; sleep .02; done
  all+=" $ms"; { [ "$ms" = none ] || [ "$ms" -gt 3000 ]; } && worst=1; sleep ".$((RANDOM % 9 + 1))"
done
[ $worst = 0 ] && echo "ok   the node knew each new Service after$all ms" || echo "BAD  a new Service took too long:$all ms"
# One connection begins before the Service exists, and one after it. Linux decides once for each connection where its packets go, so the first one is lost for good.
$K exec deploy/memory -c holder -- python3 -c '
import socket, time
go = lambda: socket.create_connection(("'$ip'", 80), 4) and "connected"
early = socket.socket(); early.setblocking(False); early.connect_ex(("'$ip'", 80)); print("early began", flush=True); time.sleep(20)
t = time.monotonic(); print("a new one:", go(), "after %.1f s" % (time.monotonic() - t))
try: print("the early one, 20 s later:", early.send(b"x") and "connected")
except OSError as e: print("the early one, 20 s later:", e.strerror)' > /tmp/early.txt 2>&1 & w=$!
until grep -q began /tmp/early.txt 2> /dev/null; do sleep .1; done
$K get service podinfo -o json | jq --arg ip $ip '{apiVersion, kind, metadata: {name: "early"}, spec: {clusterIP: $ip, selector: .spec.selector, ports: [{port: 80, targetPort: .spec.ports[0].targetPort}]}}' | $K create -f - > /dev/null
wait $w; cat /tmp/early.txt; conntrack -L -d $ip 2> /dev/null | cut -c1-170
exit $worst
