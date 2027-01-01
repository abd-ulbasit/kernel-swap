#!/bin/bash
# What does a power cut take away that comes 8 s after the lab has installed the tool? For the cause of seven bad rows, not part of the final series.
# The workflow copies the program to /usr/local/bin and calls "kernel-swap prepare". Tries 1 to 5 do just that, tries 6 to 8 with a "sync" after it.
# Two things can be lost, and each is looked at alone: the program (the lab copies it) and the links that start the two units (prepare makes them).
set -u; H=$(cd "$(dirname "$0")" && pwd); R=$(cd "$H/../.." && pwd); vm=$R/lab/vm.sh; O=${RAW:?}; mkdir -p "$O"; read -ra args <<< "${ARGS:?}"
K=$($vm ssh 'ls /lib/modules | grep ^7.3' | head -1); $vm ssh 'cp /usr/local/bin/kernel-swap /root/keep && sync'
state='echo "program: $(stat -c "%s bytes" /usr/local/bin/kernel-swap 2>&1), $([ "$(sha256sum < /root/keep)" = "$(sha256sum < /usr/local/bin/kernel-swap 2> /dev/null)" ] && echo whole || echo NOT WHOLE)"; for u in kernel-swap-boot kernel-swap-hold; do echo "$u: $(systemctl is-enabled $u 2>&1 | head -1)"; done'
for n in 1 2 3 4 5 6 7 8; do
  between=nothing; [ "$n" -gt 5 ] && between=sync
  {
    echo "run ${GITHUB_RUN_ID:-local}, try $n, after prepare: $between"
    $vm ssh 'systemctl disable kernel-swap-boot kernel-swap-hold 2>&1; rm -rf /etc/systemd/system/kernel-swap-boot.service /etc/systemd/system/kernel-swap-hold.service /etc/systemd/system/k3s.service.d/kernel-swap.conf /usr/local/libexec/kernel-swap /usr/local/bin/kernel-swap; systemctl daemon-reload; sync; sleep 2
      install -m 755 /root/keep /usr/local/bin/kernel-swap && kernel-swap prepare && echo "prepare ended well"; '"$([ $between = sync ] && echo 'sync;')"' echo "before the cut"; '"$state"
    sleep 8; kill -9 "$(cat "$R/vm/pid")"; echo "the power went"; $vm stop; $vm start "${args[@]}"; $vm waitup "" 180
    $vm ssh 'echo "after the boot"; '"$state"'; echo "units in the journal: $(journalctl -b --no-pager -u kernel-swap-boot -u kernel-swap-hold | grep -c kernel-swap)"
      if [ "$(sha256sum < /root/keep)" = "$(sha256sum < /usr/local/bin/kernel-swap 2> /dev/null)" ] && systemctl is-enabled kernel-swap-boot kernel-swap-hold > /dev/null 2>&1; then echo "nothing lost"; else echo "lost. kernel-swap swap says:"; timeout 100 kernel-swap swap --to '"$K"' 2>&1 | tail -6; echo "its exit: ${PIPESTATUS[0]}"; fi'
  } 2>&1 | tee "$O/$n.txt"
done
