#!/bin/bash
# In run 53103977140 a machine was started after a power cut and could not be reached, seven times in a row, and nothing was kept that says why.
# This cuts as often as it can, in the same way, and at the first silence it keeps what is needed to tell the tool, the disk and the network of the lab apart. Not part of the final series.
# usage: manycut.sh tool|nothing   tool: before each cut the tool is removed and installed again. nothing: the control, the tool is not touched.
set -u; what=$1; H=$(cd "$(dirname "$0")" && pwd); R=$(cd "$H/../.." && pwd); vm=$R/lab/vm.sh; O=${RAW:?}; mkdir -p "$O"; read -ra args <<< "${ARGS:?}"; go() { timeout 60 "$vm" ssh "$1"; }
U=/etc/systemd/system; end=$(( $(date +%s) + ${MINUTES:-40} * 60 )); disk=$R/vm/${args[0]}/disk.qcow2; go 'cp /usr/local/bin/kernel-swap /root/keep && sync'
# As soon as QEMU accepts it: the old process may still hold the disk or the network card for a moment.
start() { local i; for i in $(seq 1 200); do "$vm" start "${args[@]}" > "$O/start.txt" 2>&1 && { echo "$i"; return 0; }; cp "$O/start.txt" "$O/start-refused.txt"; sleep .02; done; echo "never"; return 1; }
off() { local p; p=$(cat "$R/vm/pid" 2> /dev/null) && { kill -9 "$p" 2> /dev/null; while [ -e "/proc/$p" ]; do sleep .05; done; }; "$vm" stop > /dev/null 2>&1; sleep 1; }
look() { # $1 = name of this look. Seen from the host only, because nobody can log in.
  cp "$R/vm/serial.raw" "$O/$1-console.txt"; { echo "== $1, $(date -u +%T)"; "$vm" state; "$vm" mon 'info status'; "$vm" mon 'info network'; ip -s link show lab0; ip neigh show dev lab0
    echo "-- what goes over the card in 8 s:"; sudo timeout 8 tcpdump -eni lab0 -c 40; echo "-- leases:"; sudo cat /var/lib/misc/dnsmasq.leases; echo "-- the address server said:"; sudo journalctl --no-pager -t dnsmasq-dhcp -t dnsmasq | tail -25; } > "$O/$1.txt" 2>&1; }
silent() {
  echo "NOT BACK. First look, then start it again:"; look first; off; qemu-img check "$disk" > "$O/disk-check.txt" 2>&1; echo "disk image: $(tail -1 "$O/disk-check.txt")"
  start > /dev/null; "$vm" waitup "" 90 && { echo "back at the second start"; look second; return; }; look second; off
  echo "again not back. Now with an address server that has forgotten everything:"; sudo pkill dnsmasq; sleep 1; sudo rm -f /var/lib/misc/dnsmasq.leases; sudo dnsmasq --interface=lab0 --bind-interfaces --except-interface=lo --dhcp-range=192.168.127.2,192.168.127.2,12h
  start > /dev/null; "$vm" waitup "" 90 && { echo "back after that: it was the address"; look third; return; }; look third; echo "not back after that either: it was not the address"; }
n=0; lost=0; refused=0; while [ "$(date +%s)" -lt "$end" ]; do n=$((n+1))
  if [ "$what" = tool ]; then go "systemctl disable kernel-swap-boot kernel-swap-hold 2>&1; rm -rf $U/kernel-swap-boot.service $U/kernel-swap-hold.service $U/k3s.service.d/kernel-swap.conf /usr/local/libexec/kernel-swap /usr/local/bin/kernel-swap; systemctl daemon-reload; sync; sleep 2; install -m 755 /root/keep /usr/local/bin/kernel-swap && kernel-swap prepare" > "$O/prepare.txt" 2>&1 || echo "try $n: prepare failed: $(tail -1 "$O/prepare.txt")"; else sleep 3; fi
  sleep 8; kill -9 "$(cat "$R/vm/pid")"; "$vm" stop > /dev/null; t=$(date +%s%N); i=$(start); [ "$i" = 1 ] || refused=$((refused+1))
  if ! "$vm" waitup "" 120 > /dev/null 2>&1; then echo "try $n, $what, QEMU started at attempt $i"; silent; echo "end: $n cuts, $what, lost $lost, QEMU refused the first start $refused times, NOT BACK once"; exit 1; fi
  s="back after $(( ($(date +%s%N) - t) / 1000000 )) ms"; k=; [ "$what" = tool ] && { k=", tool $(go "[ -x /usr/local/bin/kernel-swap ] && systemctl is-enabled kernel-swap-boot kernel-swap-hold > /dev/null 2>&1 && echo whole || echo lost")"; case $k in *lost*) lost=$((lost+1));; esac; }
  echo "try $n, $what, attempt $i, $s$k"
done 2>&1 | tee "$O/tries.txt"; [ "${PIPESTATUS[0]}" = 0 ]
