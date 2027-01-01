#!/bin/bash
# In the guest: the images and the log of kernel-swap get a disk of their own, and that disk stops answering when the tool begins a step. Requests then wait, without an error,
# as with a broken controller or a lost network disk. Programs that wait for it cannot be killed.
# usage: dead.sh disk                     makes that disk, once in each boot. It is btrfs in a file, behind a dm device that can be stopped
#        dead.sh at <step> <dead|slow>    waits for the step and stops the disk. dead: until somebody calls "back". slow: it answers for 0.3 s every 90 s, three times, and then always
#        dead.sh back                     it answers again
set -eu; N=ksdead; F=/var/lib/$N.img; tell() { echo "<3>dead: $*" > "${KMSG:-/dev/kmsg}"; }
stop() { dmsetup suspend --noflush --nolockfs $N; }      # no last flush: it dies as it is
case $1 in
disk)
  if mountpoint -q /var/lib/kernel-swap-log; then exit 0; fi
  command -v dmsetup > /dev/null || dnf -y -q install device-mapper
  rm -f $F; truncate -s 6G $F; L=$(losetup -f --show $F); dmsetup create $N --table "0 $(blockdev --getsz "$L") linear $L 0"; mkfs.btrfs -q /dev/mapper/$N; mkdir -p /mnt/$N; mount /dev/mapper/$N /mnt/$N
  for d in kernel-swap kernel-swap-log; do mkdir -p /mnt/$N/$d /var/lib/$d; mount --bind /mnt/$N/$d /var/lib/$d; done; for d in kernel-swap kernel-swap-log; do findmnt -no SOURCE,FSTYPE /var/lib/$d; done;;
at) exec python3 -I /root/pause.py "$2" 0 now bash /root/dead.sh "$3";;      # the tool stands still until the disk is stopped, so this is never too late
dead) stop; tell "the disk answers no more"; echo stopped;;
slow) stop; tell "the disk answers no more"; echo stopped
  for _ in 1 2 3; do sleep 90; dmsetup resume $N; sleep .3; stop; done; dmsetup resume $N; tell "the disk answers again";;
back) dmsetup resume $N; tell "the disk answers again";;
*) exit 2;;
esac
