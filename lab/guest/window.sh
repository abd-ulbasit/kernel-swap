#!/bin/bash
# The CRIU window bug on one kernel, no kexec: a client in its own network namespace talks to a server
# that is saved and restored under it. usage: window.sh <client window scaling: 0|1>   env CR=<criu binary>
set -u
ws=$1; cd /root; CR=${CR:-criu}; ip netns del c 2>/dev/null; ip link del vh 2>/dev/null
ip netns add c; ip link add vh type veth peer name vc netns c; ip addr add 10.9.0.1/24 dev vh; ip link set vh up
ip -n c addr add 10.9.0.2/24 dev vc; ip -n c link set vc up; ip netns exec c sysctl -qw net.ipv4.tcp_window_scaling="$ws"
cat > echo.py <<'P'
import socket
s = socket.socket(); s.setsockopt(1, 2, 1); s.bind(("", 7400)); s.listen(); c, _ = s.accept(); c.setsockopt(6, 1, 1)
for l in c.makefile("rb"): c.sendall(l)
P
cat > ask.py <<'P'
import socket, time
s = socket.create_connection(("10.9.0.1", 7400)); s.setsockopt(6, 1, 1); s.settimeout(60); f = s.makefile("rb"); t = time.time(); n = 0; slow = []
while time.time() - t < 20:
    a = time.time(); s.sendall(b"x" * 999 + b"\n"); f.readline(); n += 1; d = time.time() - a
    if d > .5: slow.append(round(d, 1))
    time.sleep(.05)
print("replies", n, "slow replies (s)", slow)
P
setsid python3 -I echo.py </dev/null >echo.log 2>&1 &
P=; for i in $(seq 1 100); do P=$(ss -ltnpH 'sport = :7400' | grep -o 'pid=[0-9]*' | cut -d= -f2); [ -n "$P" ] && break; sleep .1; done; [ -n "$P" ] || { echo "NOT VALID, echo server did not start"; exit 1; }
ip netns exec c python3 -I ask.py > ask.out 2>&1 & C=$!; sleep 3
look() { ss -tinH state established 'sport = :7400' | grep -o -E 'wscale:[0-9,]+|rcv_wnd:[0-9]+|snd_wnd:[0-9]+' | tr '\n' ' '; ip netns exec c ss -tinH state established 'dport = :7400' | grep -o -E 'snd_wnd:[0-9]+' | sed 's/^/client-may-send /'; }
b=$(look); rm -rf im; mkdir im; $CR dump -t "$P" -D im --tcp-established --shell-job -o d.log && $CR restore -d -D im --tcp-established --shell-job -o r.log; rc=$?; sleep 2; a=$(look); wait $C
[ $rc = 0 ] || echo "NOT VALID, criu failed: $(cat im/*.log | grep -m1 Error)"
echo "$CR $($CR --version | head -1) | client scaling $ws | criu exit $rc | before: $b | after: $a | $(cat ask.out)"; kill -9 "$P" 2>/dev/null; ip netns del c
