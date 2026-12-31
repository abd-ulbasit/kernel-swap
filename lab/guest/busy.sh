#!/bin/bash
# In the guest: keeps the disk busy until the kernel ends. Eight programs write past the cache, write through it, and delete.
# usage: busy.sh start | busy.sh jump   jump: load the running kernel again and start it with a bare "sync; kexec -e", as many guides say
set -eu
start() { systemctl -q stop busy 2>/dev/null || :   # one is left when the swap before was taken back
  systemd-run -q --unit=busy sh -c 'for i in 1 2 3 4 5 6 7 8; do (while :; do dd if=/dev/zero of=/root/busy$i bs=1M count=100 oflag=direct conv=notrunc; dd if=/dev/zero of=/root/buf$i bs=1M count=20; rm -f /root/buf$i; done) & done; wait'; sleep 3; systemctl -q is-active busy; }
case $1 in
start) start;;
jump) K=$(uname -r); kexec -s -l "/boot/vmlinuz-$K" --initrd="/boot/initramfs-$K.img" --command-line="$(sed 's/BOOT_IMAGE=[^ ]* //' /proc/cmdline)"
  start; echo "<3>busy: jump, on its way: $(cat /sys/block/vda/inflight)" > /dev/kmsg; sync; kexec -e;;
*) exit 2;;
esac
