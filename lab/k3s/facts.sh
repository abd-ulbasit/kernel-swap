#!/bin/bash
# Runs in the machine: what Kubernetes says about every pod that should be running, as JSON. Finished one-time pods are left out.
# It also looks at things Kubernetes cannot see, without help from the tool under test: the firewall rules inside each pod's own network
# (a hand swap once lost them all while every pod looked untouched), what each container prints to (a swap once left two of them writing
# to /dev/null), the numbered lines in the log of the memory pod's second container: first, last, how many, and how many do not follow the one before. And an answer from CoreDNS, and one from Traefik through port 80.
set -o pipefail; export PATH=$PATH:/var/lib/rancher/k3s/data/current/bin:/var/lib/rancher/k3s/data/current/bin/aux
rules() { for n in /run/netns/*; do ip=$(nsenter --net="$n" ip -4 -o addr show eth0 2>/dev/null | awk '{print $4}') || continue
  for f in iptables-nft iptables-legacy ip6tables-nft ip6tables-legacy; do nsenter --net="$n" $f-save 2>/dev/null | grep '^-A' | sed "s#^#${ip%/*} $f #"; done; done | sort | jq -Rsc 'split("\n") | map(select(. != ""))'; }
output=$(for d in /run/k3s/containerd/io.containerd.runtime.v2.task/k8s.io/*; do p=$(cat "$d/init.pid") && [ "$(cat "/proc/$p/comm")" != pause ] && echo "$(basename "$d") $(readlink "/proc/$p/fd/1" | cut -d: -f1) $(readlink "/proc/$p/fd/2" | cut -d: -f1)"
  done 2>/dev/null | sort | jq -Rsc 'split("\n") | map(select(. != ""))')
log=$(k3s kubectl logs deploy/memory -c neighbor 2>/dev/null | awk '/^line /{ n++; if (n == 1) first = $2; else if ($2 != last + 1) broken++; last = $2 } END { print "[" first+0 "," last+0 "," n+0 "," broken+0 "]" }')
dns=$(python3 -I - <<'P'
import socket, struct
q = struct.pack(">6H", 7, 256, 1, 0, 0, 0) + b"".join(bytes([len(x)]) + x for x in b"kubernetes.default.svc.cluster.local".split(b".")) + b"\0" + struct.pack(">2H", 1, 1)
s = socket.socket(socket.AF_INET, socket.SOCK_DGRAM); s.settimeout(2)
try: s.sendto(q, ("10.43.0.10", 53)); print(socket.inet_ntoa(s.recv(512)[-4:]))
except OSError as e: print(type(e).__name__)
P
)
web=$(curl -s -m 2 -o /dev/null -w '%{http_code}' "http://$(ip -4 -o route get 1.1.1.1 | grep -o 'src [^ ]*' | cut -d' ' -f2):80/")
k3s kubectl get pods -A -o json | jq -c --arg k "$(uname -r)" --arg b "$(cat /proc/sys/kernel/random/boot_id)" --arg c "$(cat /sys/devices/system/cpu/online)" --arg dns "$dns" --arg web "$web" --argjson rules "$(rules)" --argjson output "$output" --argjson log "$log" \
 '{kernel: $k, boot: $b, cpus: $c, dns: $dns, web: $web, rules: $rules, output: $output, log: $log, pods: [.items[] | select(.status.phase != "Succeeded") | {ns: .metadata.namespace, name: .metadata.name, uid: .metadata.uid, phase: .status.phase, ip: .status.podIP,
   ready: ([.status.conditions[]? | select(.type == "Ready") | .status == "True"] | any), containers: [.status.containerStatuses[]? | [.containerID, .restartCount]]}]}'
