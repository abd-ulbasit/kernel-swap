#!/bin/bash
# One kernel, no jump: a client in its own network talks to podinfo through the NodePort. The pod is cut off, paused, saved and resumed,
# the way a swap does it. How long after the road is open does the client go on? usage: nudge-nat-test.sh <seconds> <no|yes|tracked>
set -u; PATH=$PATH:/var/lib/rancher/k3s/data/current/bin; R="runc --root /run/containerd/runc/k8s.io --systemd-cgroup"; cd /root; O=/root/nn; rm -rf $O; mkdir $O
ip netns del c 2>/dev/null; ip link del vh 2>/dev/null; nft delete table inet khold 2>/dev/null
ip netns add c; ip link add vh type veth peer name vc netns c; ip addr add 10.9.0.1/24 dev vh; ip link set vh up; ip -n c addr add 10.9.0.2/24 dev vc; ip -n c link set vc up; ip -n c route add default via 10.9.0.1
N=$(k3s kubectl get node -o jsonpath='{.items[0].status.addresses[0].address}'); I=$(k3s kubectl get pod -l app.kubernetes.io/name=podinfo -o jsonpath='{.items[0].status.containerStatuses[0].containerID}' | cut -d/ -f3)
cat > nn.py <<'P'
import socket, sys, time
s = socket.create_connection((sys.argv[1], 31198)); s.setsockopt(6, 1, 1); s.settimeout(200); f = s.makefile("rb"); T = time.time()
while time.time() - T < 150:
    a = time.time(); s.sendall(b"GET /healthz HTTP/1.1\r\nHost: x\r\n\r\n"); n = 0
    while (l := f.readline()) != b"\r\n":
        if not l: sys.exit("closed")
        if l.lower().startswith(b"content-length"): n = int(l.split(b":")[1])
    f.read(n); d = time.time() - a
    if d > 2: print(round(d, 2), time.time()); break
    time.sleep(.02)
P
ip netns exec c python3 -I nn.py "$N" > nn.out 2>&1 & C=$!; sleep 1.5; nft -f khold.nft; $R pause "$I"; $R checkpoint --leave-running --image-path $O/i --work-path $O/w --tcp-established --file-locks "$I" >/dev/null 2>&1 || echo "NOT VALID, not saved"
sleep "$1"; $R resume "$I"; nft delete table inet khold; b=$(date +%s.%N)
case $2 in yes) python3 nudge-nat.py $O/i;; tracked) python3 nudge-nat.py $O/i --tracked;; esac
wait $C; echo "cut off for $1 s, nudge $2: waited $(cut -d' ' -f1 nn.out) s, answer $(awk -v b="$b" '{printf "%.2f", $2 - b}' nn.out) s after the road was open"; ip netns del c; rm -rf $O
