#!/bin/bash
# Does the nudge end a client's wait? One kernel, no jump: a server is saved, stays away for some seconds, and is restored.
# usage: nudge-test.sh <seconds away> <yes|no>   prints how long the client waited
set -u
cd /root; ip netns del c 2>/dev/null; ip link del vh 2>/dev/null; nft delete table inet nt 2>/dev/null
ip netns add c; ip link add vh type veth peer name vc netns c; ip addr add 10.9.0.1/24 dev vh; ip link set vh up; ip -n c addr add 10.9.0.2/24 dev vc; ip -n c link set vc up
cat > nt-echo.py <<'P'
import socket
s = socket.socket(); s.setsockopt(1, 2, 1); s.bind(("", 7500)); s.listen(); c, _ = s.accept(); c.setsockopt(6, 1, 1)
for l in c.makefile("rb"): c.sendall(l)
P
cat > nt-ask.py <<'P'
import socket, time
s = socket.create_connection(("10.9.0.1", 7500)); s.setsockopt(6, 1, 1); f = s.makefile("rb"); T = time.time(); m = 0
while True:
    a = time.time(); s.sendall(b"hello\n"); assert f.readline(); d = time.time() - a; m = max(m, d)
    if d > 2: print("client waited", round(d, 2), "until", round(time.time(), 2)); break
    if time.time() - T > 200: print("client saw no pause"); break
    time.sleep(.02)
P
setsid python3 -I nt-echo.py </dev/null >/dev/null 2>&1 & for i in $(seq 1 100); do P=$(ss -ltnpH 'sport = :7500' | grep -o 'pid=[0-9]*' | cut -d= -f2); [ -n "$P" ] && break; sleep .1; done
ip netns exec c python3 -I nt-ask.py > nt.out 2>&1 & C=$!; sleep 1.5
nft 'add table inet nt; add chain inet nt i { type filter hook prerouting priority -400; }; add rule inet nt i tcp dport 7500 drop; add chain inet nt o { type filter hook postrouting priority 400; }; add rule inet nt o tcp sport 7500 drop'
rm -rf nt.im; mkdir nt.im; criu dump -t "$P" -D nt.im --tcp-established --shell-job -o d.log || { echo "NOT VALID, dump failed"; exit 1; }
sleep "$1"; criu restore -d -D nt.im --tcp-established --shell-job -o r.log || { echo "NOT VALID, restore failed"; exit 1; }
nft delete table inet nt; back=$(date +%s.%N); [ "$2" = yes ] && python3 -I nudge.py nt.im 7500; wait $C
echo "away $1 s, nudge $2: $(cat nt.out), that is $(awk -v b="$back" '{print $5 - b}' nt.out) s after traffic was open"
kill -9 "$P" 2>/dev/null; ip netns del c
