#!/bin/bash
# In the guest: something goes wrong when kernel-swap begins a step. What, is the last word:
#   kernel-swap  the tool is killed with -9, as the kernel does when memory runs out. It cannot clean up after itself then. This is what happens without a last word
#   criu         CRIU is killed, so one pod cannot be saved or restored
#   full         the disk is full until the tool gives up, so CRIU fails by itself and can still clean up
#   pause        the tool stops for <delay> seconds and goes on, as if another pod of many GiB came back in that time
# usage: kill9.sh now <step> [delay s] [what]    waits for the step in this kernel, before the jump
#        kill9.sh boot <step> [delay s] [what]   does the same once in the next boot, for the steps of the restore
set -u; step=$2; delay=${3:-0}; what=${4:-kernel-swap}; log=/var/lib/kernel-swap-log/log.txt; unit=/etc/systemd/system/kill9.service
link=/etc/systemd/system/sysinit.target.wants/kill9.service        # "enable" makes it. While it is there, systemd never forgets the unit, and a later "now" cannot start
tell() { echo "<3>kill9: $* at step $step" > /dev/kmsg; }
strike() {
  sleep "$delay"
  for _ in $(seq 1 1000); do pkill -9 -x "$what" && { tell "$what killed"; return 0; }; sleep .01; done        # CRIU starts a moment after the step
  tell "no $what to kill"; return 1; }
hold_back() { pkill -STOP -x kernel-swap && sleep "$delay" && pkill -CONT -x kernel-swap && tell "kernel-swap paused for $delay s"; }
undone() { dmesg | grep -c "kernel-swap: step undo-"; }
fill() {
  local d=/var/lib/kill9-full n=0 before; before=$(undone); mkdir -p $d; trap 'rm -rf /var/lib/kill9-full' EXIT
  for i in $(seq 1 1200); do
    for size in 1G 128M 16M; do while fallocate -l $size $d/$((n += 1)) 2> /dev/null; do :; done; done      # again and again: btrfs gives the room of deleted files back late
    [ "$i" = 1 ] && tell "disk full"; [ "$(undone)" -gt "$before" ] && return 0; sleep .05
  done; tell "nobody gave up"; return 1; }
case $1 in
now|booted)
  # Every step is in the kernel's log too. Reading along there is quick enough for a step of a few milliseconds. -W: only what comes from now on.
  from=-W; [ "$1" = booted ] && from=-w
  timeout 300 grep -m1 -q "kernel-swap: step $step\$" < <(exec dmesg $from) || { tell "waited for nothing"; exit 1; }
  case $what in pause) hold_back;; full) fill;; *) strike;; esac;;
boot) printf '[Unit]\nDefaultDependencies=no\nAfter=local-fs.target\nBefore=kernel-swap-boot.service\n[Service]\nExecStartPre=/bin/rm -f %s %s\nExecStartPre=/bin/sync\nExecStart=/bin/bash /root/kill9.sh booted %s %s %s\n[Install]\nWantedBy=sysinit.target\n' "$unit" "$link" "$step" "$delay" "$what" > "$unit"
     systemctl daemon-reload && systemctl -q enable kill9.service && sync;;
*) exit 2;;
esac
