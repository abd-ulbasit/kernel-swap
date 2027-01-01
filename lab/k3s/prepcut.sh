#!/bin/bash
# What does a power cut take away that comes 8 s after the lab has installed the tool, and does the machine always come back? Not part of the final series.
# usage: prepcut.sh tool|nothing     "tool": install and prepare before each cut, as the lab does. "nothing": the same cuts at the same moments, and nothing is installed.
# The console of every boot is kept. The first time the machine does not come back it is started once more, and then this ends.
set -u; what=$1; H=$(cd "$(dirname "$0")" && pwd); R=$(cd "$H/../.." && pwd); vm=$R/lab/vm.sh; O=${RAW:?}; mkdir -p "$O"; read -ra args <<< "${ARGS:?}"; go() { timeout 100 "$vm" ssh "$1"; }
K=$(go 'ls /lib/modules | grep ^7.3' | head -1); go 'cp /usr/local/bin/kernel-swap /root/keep && sync'
state='echo "program: $(stat -c "%s bytes" /usr/local/bin/kernel-swap 2>&1), $([ "$(sha256sum < /root/keep)" = "$(sha256sum < /usr/local/bin/kernel-swap 2> /dev/null)" ] && echo whole || echo NOT WHOLE)"; for u in kernel-swap-boot kernel-swap-hold; do echo "$u: $(systemctl is-enabled $u 2>&1 | head -1)"; done'
gone='systemctl disable kernel-swap-boot kernel-swap-hold 2>&1; rm -rf /etc/systemd/system/kernel-swap-boot.service /etc/systemd/system/kernel-swap-hold.service /etc/systemd/system/k3s.service.d/kernel-swap.conf /usr/local/libexec/kernel-swap /usr/local/bin/kernel-swap; systemctl daemon-reload; sync; sleep 2'
for n in 1 2 3 4 5 6 7 8; do
  echo "run ${GITHUB_RUN_ID:-local}, try $n, before the cut: $what"
  if [ "$what" = tool ]; then go "$gone; install -m 755 /root/keep /usr/local/bin/kernel-swap && kernel-swap prepare && echo 'prepare ended well'; $state"; else go 'sleep 3; cat /proc/uptime'; fi
  sleep 8; kill -9 "$(cat "$R/vm/pid")"; echo "the power went"; $vm stop; cp "$R/vm/serial.raw" "$O/console-$n-before.txt"
  $vm start "${args[@]}"; back=yes; $vm waitup "" 180 || back=no; cp "$R/vm/serial.raw" "$O/console-$n-after.txt"
  if [ $back = no ]; then
    echo "NOT BACK. Once more:"; "$vm" state; ip neigh show dev lab0; kill -9 "$(cat "$R/vm/pid")"; $vm stop; $vm start "${args[@]}"; $vm waitup "" 180 || echo "again not back"; cp "$R/vm/serial.raw" "$O/console-$n-again.txt"; break
  fi
  [ "$what" = tool ] && go "$state"'; echo "units in the journal: $(journalctl -b --no-pager -u kernel-swap-boot -u kernel-swap-hold | grep -c kernel-swap)"; command -v kernel-swap || { echo "kernel-swap swap says:"; timeout 60 kernel-swap swap --to '"$K"' 2>&1 | tail -3; }'
done 2>&1 | tee "$O/tries.txt"
