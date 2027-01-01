#!/bin/bash
# Why did a machine not come back in run 53103977140? The same steps again, and this time the console of every boot is kept. Not part of the final series.
# usage: quickcut.sh tool|nothing   the new machine is started at once after the old one was killed, as in that run. "nothing": without touching the tool.
#        quickcut.sh half           states that a half finished "prepare" could leave, made by hand and followed by a clean power cut
set -u; what=$1; H=$(cd "$(dirname "$0")" && pwd); R=$(cd "$H/../.." && pwd); vm=$R/lab/vm.sh; O=${RAW:?}; mkdir -p "$O"; read -ra args <<< "${ARGS:?}"; go() { timeout 150 "$vm" ssh "$1"; }
bin=/usr/local/libexec/kernel-swap/kernel-swap; U=/etc/systemd/system; go 'cp /usr/local/bin/kernel-swap /root/keep && sync'
see() { echo "-- seen from the host:"; "$vm" state; "$vm" mon info status; "$vm" mon info network; "$vm" mon info block | head -6; ip -s link show lab0; ip neigh show dev lab0; ps ax | grep "[q]emu-system" | cut -c1-90; }
clean() { local p; p=$(cat "$R/vm/pid" 2> /dev/null) && { kill -9 "$p" 2> /dev/null; while [ -e "/proc/$p" ]; do sleep .1; done; }; $vm stop; sleep 1; $vm start "${args[@]}"; echo "start ended with $?"; $vm waitup "" 180; }
look='echo "ssh works, up $(cut -d" " -f1 /proc/uptime) s, system: $(systemctl is-system-running)"; for u in kernel-swap-boot kernel-swap-hold; do echo "$u: $(systemctl is-enabled $u 2>&1 | head -1), $(systemctl is-active $u 2>&1 | head -1)"; done; ls -l '"$U"'/kernel-swap-* '"$U"'/k3s.service.d '"$bin"' 2>&1 | cut -c1-120; echo "failed units: $(systemctl --failed --no-legend --plain | cut -d" " -f1 | tr "\n" " ")"; echo "tables of the tool: $(nft list tables | grep -c kernel)"; for i in $(seq 1 60); do r=$(k3s kubectl get pods -A --no-headers 2> /dev/null | awk "\$4==\"Running\"{split(\$3,a,\"/\"); if(a[1]==a[2])n++} END{print n+0}"); k3s crictl ps -q 2> /dev/null | sort > /root/now; n=$(wc -l < /root/now); o=$(comm -12 /root/now /root/ids | wc -l); a=$(systemctl is-active k3s); [ "$a" = active ] && [ "$r" = 9 ] && [ "$n" -ge 9 ] && [ "$o" = 0 ] && break; sleep 2; done; echo "k3s: $a, pods ready: $r, containers: $n, old ones among them: $o, up $(cut -d" " -f1 /proc/uptime) s"'
if [ "$what" = half ]; then
  i=0; while IFS='|' read -r name cmd; do i=$((i+1)); echo "=== state $i: $name"
    go "rm -f $U/kernel-swap-*; install -m 755 /root/keep /usr/local/bin/kernel-swap; systemctl daemon-reload; kernel-swap prepare && echo 'prepare ended well'; $cmd; k3s crictl ps -q | sort > /root/ids; echo \"containers before the cut: \$(wc -l < /root/ids)\"; sync" < /dev/null
    clean < /dev/null || { echo "NOT BACK"; see < /dev/null; }; cp "$R/vm/serial.raw" "$O/half-$i.txt"; go "$look" < /dev/null
  done <<< "both units enabled, program missing|rm -f $bin
both units enabled, program empty|: > $bin
hold enabled, boot not|systemctl disable kernel-swap-boot
hold and boot unit empty, links there|: > $U/kernel-swap-hold.service; : > $U/kernel-swap-boot.service
addition for k3s empty|: > $U/k3s.service.d/kernel-swap.conf
all three unit files empty and program empty|: > $U/kernel-swap-hold.service; : > $U/kernel-swap-boot.service; : > $U/k3s.service.d/kernel-swap.conf; : > $bin"
else
  for n in 1 2 3 4 5 6; do
    echo "run ${GITHUB_RUN_ID:-local}, try $n, before the cut: $what"
    if [ "$what" = tool ]; then go "systemctl disable kernel-swap-boot kernel-swap-hold 2>&1; rm -rf $U/kernel-swap-boot.service $U/kernel-swap-hold.service $U/k3s.service.d/kernel-swap.conf ${bin%/*} /usr/local/bin/kernel-swap; systemctl daemon-reload; sync; sleep 2; install -m 755 /root/keep /usr/local/bin/kernel-swap && kernel-swap prepare && echo 'prepare ended well'"; else go 'sleep 3; cut -d" " -f1 /proc/uptime'; fi
    sleep 8; kill -9 "$(cat "$R/vm/pid")"; echo "the power went"; $vm stop; $vm start "${args[@]}"; echo "start ended with $?"
    if ! $vm waitup "" 120; then
      cp "$R/vm/serial.raw" "$O/$n-not-back.txt"; echo "NOT BACK"; see; echo "-- once more, after the old machine is gone:"; clean || { echo "AGAIN NOT BACK"; see; cp "$R/vm/serial.raw" "$O/$n-again.txt"; break; }
      cp "$R/vm/serial.raw" "$O/$n-again.txt"
    else cp "$R/vm/serial.raw" "$O/$n-back.txt"; fi
    [ "$what" = tool ] && go "$look"
  done
fi 2>&1 | tee "$O/tries.txt"
