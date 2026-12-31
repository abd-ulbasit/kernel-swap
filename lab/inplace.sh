#!/bin/bash
# Does ordinary shared memory stay in place through the jump, without a copy? usage: inplace.sh <label> <MiB> <runs>
# Needs a running machine from lab/vm.sh. Both kernels get kho=on liveupdate=on.
set -u
R=$(cd "$(dirname "$0")/.." && pwd); vm=$R/lab/vm.sh; O=$R/results/raw/inplace-$1; mkdir -p "$O"; W=${BOOTWAIT:-120}
b=$($vm waitup "" 20) || exit 1; $vm put "$R/lab/guest/inplace.py"
jump() { # $1 = shell text to run before the jump
  $vm ssh "$1; K=\$(ls /lib/modules | grep -v \"^\$(uname -r)\\\$\" | head -1); kexec -s -l /boot/vmlinuz-\$K --initrd=/boot/initramfs-\$K.img --command-line=\"\$(sed 's/BOOT_IMAGE=[^ ]* //; s/ kho=on liveupdate=on//' /proc/cmdline) kho=on liveupdate=on\" && sync && (setsid sh -c 'sleep .5; kexec -e' >/dev/null 2>&1 &)"
  n=$($vm waitup "$b" "$W") || { echo "NOT BACK" | tee -a "$O/summary.txt"; exit 1; }; b=$n; }
$vm ssh 'grep -q liveupdate=on /proc/cmdline' || jump true
for i in $(seq 1 "$3"); do
  jump "rm -f /root/ip.log; setsid python3 -I /root/inplace.py save $2 </dev/null >/root/ip.log 2>&1 & for i in \$(seq 1 200); do grep -q -E 'preserved|Error' /root/ip.log && break; sleep .2; done; cat /root/ip.log" | tee -a "$O/summary.txt"
  $vm ssh 'python3 -I /root/inplace.py load; echo "exit $?"; dmesg | grep -i -E "liveupdate|luo|KHO" | head -5 >&2' 2>>"$O/dmesg.txt" | tee -a "$O/summary.txt"
done
