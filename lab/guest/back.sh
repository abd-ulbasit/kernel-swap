#!/bin/bash
# Early in the new boot: restore the frozen process, then let its network traffic through again.
[ -e /root/swap.pending ] || exit 0
MODE=$(cat /root/swap.mode); D=$(cat /root/swap.dir); CR=criu; [ "$MODE" = luo ] && CR=/root/criu-luo/criu/criu
TTY=/dev/$(sed 's/.*console=\(tty[A-Z0-9]*\).*/\1/' /proc/cmdline)
mark() { echo "@@ $*" > "$TTY"; echo "$(date +%s.%N) $*" >> /root/swap.log; }
mark "back-start uptime $(cut -d' ' -f1 /proc/uptime) kernel $(uname -r) cpus $(nproc)"
# Give the machine its old address back at once. Waiting for DHCP would only add to the pause.
read -r IF AD GW < /root/swap.net
for i in $(seq 1 200); do [ -e "/sys/class/net/$IF" ] && break; sleep .05; done
ip link set "$IF" up; ip addr add "$AD" dev "$IF"; ip route add default via "$GW" dev "$IF"; mark net-up
C="--tcp-established --shell-job --file-locks"; X=
[ "$MODE" = luo ] && X=--memfd-images
[ "$MODE" = direct ] && C="$C --image-io-mode direct"
if [[ $MODE = *lazy* ]]; then $CR lazy-pages -D "$D/full" -o lp.log -d; X=--lazy-pages; for i in $(seq 1 50); do [ -S "$D/full/lazy-pages.socket" ] && break; sleep .02; done; fi
if $CR restore -d -D "$D/full" $C $X -o r.log; then mark restore-ok; else mark "RESTORE-FAIL $(grep Error "$D/full/r.log" | head -3 | tr '\n' ' ')"; fi
nft delete table inet hold; rm -f /root/swap.pending; mark released
[ -e /root/swap.nudge ] && mark "$(python3 -I /root/nudge.py "$D/full" 7300 2>&1 | tail -1)"; true
