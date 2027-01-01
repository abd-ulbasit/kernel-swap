#!/bin/bash
# The half of lab/k3s/prepcut.sh that runs in the machine. Not part of the tool.
# list: every folder, file and link in the places that prepare writes to, with the content, and what systemd says of the units. The lab's own copy of the program is in it too.
# away: takes away all that was not there before the machine ever had the tool. Needs /root/before.
# go <now|later|again>: installs the program as a person does, runs prepare and says PREPARED. "again": a first prepare ends before its sync, and a second one finds all in place.
set -u; places=(/etc/criu /etc/systemd/system /usr/local/libexec /usr/local/bin/kernel-swap)
case $1 in
list) echo "boot $(cat /proc/sys/kernel/random/boot_id)"; find "${places[@]}" -printf '%y %m %p %l\n' 2> /dev/null | sort; find "${places[@]}" -type f -exec sha256sum {} + 2> /dev/null | sort -k 2
  for u in kernel-swap-boot kernel-swap-hold; do echo "unit $u $(systemctl is-enabled $u 2>&1 | head -1)"; done;;
away) find "${places[@]}" 2> /dev/null | sort > /root/now; comm -13 /root/before /root/now | sort -r | while IFS= read -r p; do rm -d "$p"; done; systemctl daemon-reload; sync;;
first) find "${places[@]}" 2> /dev/null | sort > /root/before; mkdir -p /root/nosync; printf '#!/bin/sh\necho "no sync: the power goes here" >&2; exit 1\n' > /root/nosync/sync; chmod 755 /root/nosync/sync; sync;;
safe) kernel-swap prepare && sync;;
go) # A machine that has just started writes a lot, and then others make the tool's files safe. A person installs it on one that has come to rest.
  until [ "$(cut -d. -f1 /proc/uptime)" -ge "${REST:-120}" ]; do sleep 1; done; install -m 755 /root/kernel-swap /usr/local/bin/ && sync || exit 1
  [ "$2" = again ] && { PATH=/root/nosync:$PATH kernel-swap prepare; echo "first prepare ended with $?"; }
  a=$(date +%s%N); kernel-swap prepare; e=$?; b=$(date +%s%N); [ $e = 0 ] && echo "PREPARED in $(( (b - a) / 1000000 )) ms" || echo "prepare ended with $e";;
*) echo "unknown word $1" >&2; exit 2;;
esac
