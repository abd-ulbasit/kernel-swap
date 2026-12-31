#!/bin/bash
# Freeze one process with CRIU, jump to another kernel with kexec. Runs only inside the throwaway machine.
# usage: swap.sh <mode> <kernel release> [dry]   env IMGDIR=<folder for the images>
# mode: disk (write, read back at once), lazy (read back on demand), direct (as disk, past the page cache),
#       lazydirect, prelazy (copy once while the program still runs, then only what changed; x86 only), pre, luo
# Phase marks go to the serial port, where the Mac stamps them with one clock.
set -u
MODE=$1; K=$2; DRY=${3:-}; D=${IMGDIR:-/root}/img; CR=${CRIU:-criu}; [ "$MODE" = luo ] && CR=/root/criu-luo/criu/criu
TTY=/dev/$(sed 's/.*console=\(tty[A-Z0-9]*\).*/\1/' /proc/cmdline)
mark() { echo "@@ $*" > "$TTY"; echo "$(date +%s.%N) $*" >> /root/swap.log; }
: > /root/swap.log; P=$(pgrep -f 'holder.py 7300' | head -1); [ -n "$P" ] || { mark "ABORT no holder"; exit 1; }
rm -rf "$D"; mark "probe $(python3 -I /root/probe.py "${IMGDIR:-/root}")"; mkdir -p "$D/pre" "$D/full"; echo "$MODE" > /root/swap.mode; echo "$D" > /root/swap.dir
kexec -s -l "/boot/vmlinuz-$K" --initrd="/boot/initramfs-$K.img" --command-line="$(sed 's/BOOT_IMAGE=[^ ]* //' /proc/cmdline) ${EXTRA:-}" || { mark "ABORT kexec load"; exit 1; }
sync; mark "loaded cpus $(nproc) rss_kb $(awk '/VmRSS/{print $2}' "/proc/$P/status") avail_mb $(free -m | awk 'NR==2{print $7}') kernel $(uname -r)"
C="--tcp-established --shell-job --file-locks"; X=
case $MODE in *direct) C="$C --image-io-mode direct";; esac
if [[ $MODE = pre* ]]; then mark predump-start; $CR pre-dump -t "$P" -D "$D/pre" --track-mem $C -o d.log || { mark "ABORT pre-dump $(grep -m1 Error "$D/pre/d.log")"; exit 1; }; sync; mark predump-end; X="--prev-images-dir ../pre --track-mem"; fi
[ "$MODE" = luo ] && X="--memfd-images"
set -- $(ip -4 route show default | head -1); echo "$5 $(ip -4 -br addr show dev "$5" | awk '{print $3}') $3" > /root/swap.net
if [ -n "${NUDGE:-}" ]; then touch /root/swap.nudge; else rm -f /root/swap.nudge; fi
nft -f /root/hold.nft; touch /root/swap.pending; mark freeze-start
if ! $CR dump -t "$P" -D "$D/full" $C $X -o d.log; then
  mark "ABORT dump $(grep -m2 Error "$D/full/d.log" | tr '\n' ' ')"; nft delete table inet hold; rm -f /root/swap.pending; exit 1; fi
mark dump-end; sync; mark "sync-end img_kb $(du -sk "$D" | cut -f1)"
[ "$DRY" = dry ] && exit 0
mark kexec-now; kexec -e
