#!/bin/bash
# One throwaway QEMU machine at a time. Nothing here touches the Mac's own kernel or Colima.
# usage: vm.sh new <aarch64|x86_64> | start <arch> <cpus> <MiB> [extra qemu args] | ssh <cmd> | put <files> | state | mon <cmd> | stop
set -eu
PY=/opt/homebrew/bin/python3; [ -x "$PY" ] || PY=python3
R=$(cd "$(dirname "$0")/.." && pwd); V=$R/vm; [ ! -L "$V" ] || V=$(cd "$V" && pwd -P); P=${SSHPORT:-2299}; G=${GUEST:-127.0.0.1}; KEY=$V/id_lab
# vm/ may be a link, when a copy of lab/ runs a series. "stop" knows its machine by the path, so the path has to be the real one.
SSHO=(-q -i "$KEY" -o StrictHostKeyChecking=no -o UserKnownHostsFile=/dev/null -o ConnectTimeout=4 -o ServerAliveInterval=3 -o ServerAliveCountMax=4 -o LogLevel=ERROR)
c=$1; shift
case $c in
new) a=$1; d=$V/$a; mkdir -p "$d/seed"
  [ -f "$KEY" ] || ssh-keygen -q -t ed25519 -N '' -C lab -f "$KEY"
  [ -e "$d/disk.qcow2" ] && { echo "$d/disk.qcow2 exists, remove it by hand first" >&2; exit 1; }
  qemu-img create -q -f qcow2 -F qcow2 -b "$V/dl/Fedora-Cloud-Base-Generic-45-1.4.$a.qcow2" "$d/disk.qcow2" "${DISK:-14G}"
  printf 'instance-id: lab-%s\nlocal-hostname: lab\n' "$a" > "$d/seed/meta-data"
  printf '#cloud-config\ndisable_root: false\nssh_pwauth: false\nusers:\n- name: root\n  lock_passwd: true\n  ssh_authorized_keys: ["%s"]\n' "$(cat "$KEY.pub")" > "$d/seed/user-data"
  if command -v hdiutil >/dev/null; then hdiutil makehybrid -quiet -ov -o "$d/seed.iso" -iso -joliet -default-volume-name cidata "$d/seed"
  else genisoimage -quiet -o "$d/seed.iso" -V cidata -J -r "$d/seed"; fi
  [ "$a" = aarch64 ] && cp /opt/homebrew/share/qemu/edk2-arm-vars.fd "$d/vars.fd"; ls -la "$d";;
start) a=$1 n=$2 m=$3; shift 3; d=$V/$a
  [ -f "$V/pid" ] && kill -0 "$(cat "$V/pid")" 2>/dev/null && { echo "a machine is already running" >&2; exit 1; }
  if [ "$a" = aarch64 ]; then
    M=("${QEMU:-qemu-system-aarch64}" -M "${MACH:-virt,gic-version=3}" -accel "${ACCEL:-hvf}" -cpu "${CPU:-host}"
      -drive if=pflash,format=raw,readonly=on,file=/opt/homebrew/share/qemu/edk2-aarch64-code.fd -drive "if=pflash,format=raw,file=$d/vars.fd")
  else M=(qemu-system-x86_64 -M "${MACH:-q35}" -accel "${ACCEL:-tcg,thread=multi}" -cpu "${CPU:-max}"); fi
  # PORTS: the same number on both sides, or <port here>:<port in the machine>, or with NET=gv also <port here>:<address>:<port>.
  FWD=hostfwd=tcp:127.0.0.1:$P-:22; for p in ${PORTS:-7300}; do FWD=$FWD,hostfwd=tcp:127.0.0.1:${p%%:*}-:${p##*:}; done
  rm -f "$V/serial.log" "$V/serial.raw" "$V/trace.log" "$V/serial.sock"
  # NET=gv: a user network that uses TCP window scaling, as real clients do. QEMU's own user network does not,
  # and that sets off a CRIU bug (docs/FINDINGS.md) that has nothing to do with the kernel change.
  # NET=tap: a real network card of the host, made by lab/runner.sh. The client is then the host's own TCP. Needs GUEST=192.168.127.2 SSHPORT=22.
  [ "${NET:-}" = tap ] && NET=tap,id=n0,ifname=lab0,script=no,downscript=no
  if [ "${NET:-}" = gv ]; then rm -f "$V/gv.sock" "$V/gvapi.sock"
    nohup "$V/tools/gv/gvproxy" -listen "unix://$V/gvapi.sock" -listen-qemu "unix://$V/gv.sock" -ssh-port $P -pid-file "$V/gv.pid" >"$V/gv.log" 2>&1 &
    for i in $(seq 1 100); do [ -S "$V/gv.sock" ] && [ -S "$V/gvapi.sock" ] && break; sleep .1; done
    for p in ${PORTS:-7300}; do to=${p#*:}; case $to in *:*) ;; *) to=192.168.127.2:$to;; esac; curl -sf --unix-socket "$V/gvapi.sock" http://gv/services/forwarder/expose -d "{\"local\":\"127.0.0.1:${p%%:*}\",\"remote\":\"$to\"}" || { echo "no forward for port $p" >&2; exit 1; }; done
    NET=stream,id=n0,addr.type=unix,addr.path=$V/gv.sock; MAC=,mac=5a:94:ef:e4:0c:ee; fi
  "${M[@]}" -smp "$n" -m "$m" -display none -chardev "socket,id=s0,path=$V/serial.sock,server=on,wait=off,logfile=$V/serial.raw" -serial chardev:s0 -pidfile "$V/pid" -monitor "unix:$V/mon.sock,server,nowait" \
    -drive "if=virtio,file=$d/disk.qcow2,format=qcow2,cache=${CACHE:-none},discard=unmap" -drive "if=virtio,format=raw,readonly=on,file=$d/seed.iso" \
    -netdev "${NET:-user,id=n0,$FWD}" -device "virtio-net-pci,netdev=n0,romfile=${MAC:-}" -D "$V/trace.log" "$@" ${VMARGS:-} -daemonize
  nohup "$PY" -I "$R/lab/seriallog.py" "$V/serial.sock" "$V/serial.log" >/dev/null 2>&1 &
  echo "started $a cpus=$n mem=$m pid $(cat "$V/pid")";;
ssh) if [ $# = 0 ]; then exec ssh "${SSHO[@]}" -p $P "root@$G" bash -s; else exec ssh "${SSHO[@]}" -p $P "root@$G" "$@"; fi;;
put) exec scp "${SSHO[@]}" -P $P "$@" "root@$G:/root/";;
get) exec scp "${SSHO[@]}" -P $P "root@$G:$1" "$2";;
waitup) # wait for a boot id different from $1, at most $2 seconds
  e=$(( $(date +%s) + ${2:-60} )); while [ "$(date +%s)" -lt $e ]; do b=$("$0" ssh cat /proc/sys/kernel/random/boot_id 2>/dev/null || true); [ -n "$b" ] && [ "$b" != "${1:-}" ] && { echo "$b"; exit 0; }; sleep 0.5; done; echo "NOT BACK after ${2:-60} s" >&2; exit 1;;
mon) exec "$PY" -I "$R/lab/mon.py" "$V/mon.sock" "$*";;
state) kill -0 "$(cat "$V/pid" 2>/dev/null)" 2>/dev/null && ps -o pid,pcpu,rss,etime -p "$(cat "$V/pid")" || echo "not running";;
stop) # A stuck QEMU ignores the polite signal, so force it, and only say "stopped" once the process is really gone.
  [ -f "$V/gv.pid" ] && { kill "$(cat "$V/gv.pid")" 2>/dev/null || true; rm -f "$V/gv.pid"; }
  pid=$(cat "$V/pid" 2>/dev/null || true); [ -n "$pid" ] || { echo "no machine recorded"; exit 0; }
  case $(ps -o command= -p "$pid" 2>/dev/null) in *"$V/mon.sock"*) ;; *) rm -f "$V/pid"; echo "already gone"; exit 0;; esac
  kill "$pid" 2>/dev/null || true; for i in $(seq 1 40); do kill -0 "$pid" 2>/dev/null || break; sleep .25; done
  if kill -0 "$pid" 2>/dev/null; then echo "ignored the stop signal, forcing" >&2; kill -9 "$pid"; for i in $(seq 1 40); do kill -0 "$pid" 2>/dev/null || break; sleep .25; done; fi
  kill -0 "$pid" 2>/dev/null && { echo "STILL RUNNING: $pid" >&2; exit 1; }
  rm -f "$V/pid"; echo stopped;;
esac
