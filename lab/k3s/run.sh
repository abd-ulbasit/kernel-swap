#!/bin/bash
# One measured change of the running system on the k3s node, watched from outside. Always adds a row.
# usage: run.sh <way: swap|busy|reboot|busy-reboot|kexec|busy-kexec|kill:<step>[:<delay s>]|fail:<step>[:<delay s>]|full:<step>>   needs lab/vm.sh started with NET=tap, lab/k3s/node.sh done inside
# kill:<step>: a swap whose program is killed with -9 at a step before the jump. Then k3s is started, as a person would, and the pods must go on.
# fail:<step>: CRIU is killed there, so one pod cannot be saved. The tool has to wake all of them, and starts k3s itself.
# full:<step>: the disk is full from there until the tool gives up. Here CRIU can clean up, so every pod has to go on. "facts" is before the save, "seal" after it.
# reboot: systemctl reboot. kexec: systemctl kexec, so a new kernel without firmware, and all pods start again. swap: this project. busy: the same while other programs keep the disk busy.
# busy-reboot and busy-kexec: the same load, so that a swap under load is not held against a reboot without. The load ends with the kernel in all three, which the judge checks.
set -u
R=$(cd "$(dirname "$0")/../.." && pwd); way=$1; vm=$R/lab/vm.sh; H=${GUEST:?}; RAW=${RAW:-$R/results/raw-k3s}; CSV=${CSV:-$R/results/k3s.csv}
PY=/opt/homebrew/bin/python3; [ -x "$PY" ] || PY=python3
A=$($vm ssh uname -m); i=1; name=${way//:/-}; while [ -e "$RAW/$A-$name-$i" ]; do i=$((i+1)); done; O=$RAW/$A-$name-$i; mkdir -p "$O"; now() { "$PY" -c 'import time; print(time.time())'; }
export RUN_ID; RUN_ID=$(od -An -N8 -tx1 /dev/urandom | tr -d ' \n'); mark() { jq -c --arg r "$RUN_ID" '. + {run: $r}'; }      # in every file of this run, so that the judge can see a mix of two
facts() { timeout 20 "$vm" ssh 'bash /root/facts.sh' 2>/dev/null | mark; }
as=; row() { touch "$O/stop"; wait; uptime | grep -o 'load average.*' > "$O/host.txt"; echo "run ${GITHUB_RUN_ID:-local}" >> "$O/host.txt"; rm -f "$O/stop"
  $vm ssh 'journalctl -b -o short-monotonic --no-pager -u k3s | tail -60; ls /var/lib/kernel-swap 2>/dev/null; cat /var/lib/kernel-swap-log/log.txt 2>/dev/null; journalctl -k -b -1 -o short-monotonic --no-pager 2>/dev/null | grep kill9:; dmesg | grep kill9:' > "$O/guest.txt" 2>&1      # also what broke something before the jump
  $vm ssh 'rm -rf /var/lib/kill9-full'      # a tool that jumps with a full disk leaves it full
  "$PY" -I "$R/lab/k3s/judge.py" "$O" "$(basename "$O")" "${as:-$way}" "$CSV"; code=$?
  [ $code = 0 ] || $vm ssh 'tar cz -C /var/lib/kernel-swap-log .' > "$O/tool-log.tgz"      # with the whole log of CRIU, if that is what failed
  exit $code; }
# The run before may have just ended, and some pods call themselves ready only after half a minute. Not being calm after 3 minutes is for the judge to say.
$vm ssh 'for _ in $(seq 1 90); do bash /root/facts.sh | jq -e "all(.pods[]; .ready)" > /dev/null && break; sleep 2; done'
facts > "$O/before.json"; "$PY" -I "$R/lab/k3s/clients.py" "$H" "$O/stop" 600 > "$O/clients.json" 2> "$O/clients.err" & sleep "${WARM:-8}"
K=$($vm ssh 'case $(uname -r) in 7.2.*) ls /lib/modules | grep ^7.3;; *) ls /lib/modules | grep ^7.2;; esac' | head -1)
load="kexec -s -l /boot/vmlinuz-$K --initrd=/boot/initramfs-$K.img --command-line=\"\$(sed 's/BOOT_IMAGE=[^ ]* //' /proc/cmdline)\""
who=; case $way in kill:*) who=kernel-swap;; fail:*) who=criu; as=failed;; full:*) who=full; as=failed;; esac
[ -z "$who" ] || { IFS=: read -r _ step delay <<< "$way"; way=killed; $vm ssh "systemd-run -q --unit=kill9 --collect bash /root/kill9.sh now $step ${delay:-0} $who" || row; }
writers=; writing() { $vm ssh "systemctl is-active busy" || :; }
case $way in
busy*) way=${way#busy}; way=${way#-}; way=${way:-swap}; $vm ssh "bash /root/busy.sh start" || row; writers=$(writing);;
*) $vm ssh "systemctl -q stop busy 2>/dev/null || :";;      # one is left when a busy swap was taken back
esac
kills() { $vm ssh "dmesg | grep -cE 'kill9: (.* killed|disk full) at step'" || :; }; before=$(kills); killed=null      # in this boot
report() { $vm ssh "jq -c '{When, Outcome}' /var/lib/kernel-swap-log/result.json" 2>/dev/null || echo null; }; was=$(report); said=null
$vm put "$R/lab/guest/sealwait.py" > /dev/null; timeout 600 "$vm" ssh 'btrfs filesystem usage -b / | head -20; stat -c "%n %s %b" /root/busy? /root/buf? 2>/dev/null; python3 -I /root/sealwait.py' > "$O/probe.txt" 2>&1 & probe=$!
trigger=$(now); verify=null
case $way in
reboot) $vm ssh 'nohup systemctl reboot >/dev/null 2>&1 &';;
kexec) $vm ssh "$load && nohup systemctl kexec >/dev/null 2>&1 &";;
swap|killed) $vm ssh "nohup kernel-swap swap --to $K >/root/swap.out 2>&1 </dev/null &";;
esac || row
if [ $way = killed ]; then for n in $(seq 1 240); do sleep .5; $vm ssh "systemctl -q is-active kill9" || break; done; sleep 1; [ $who != kernel-swap ] || $vm ssh "systemctl start k3s"; fi
old=$(jq -r .boot "$O/before.json"); ids=$(jq -c '[.pods[].containers[][0]]' "$O/before.json")
# After that it goes on watching for 120 s: a pod that came back broken is restarted only after its health check failed 3 times in a row, 10 s apart, for every pod here that has one.
# Done when all 9 pods are ready on the new boot. After a restart the API repeats the old status at first, so there every container must also be a new one.
for n in $(seq 1 300); do sleep 1; facts > "$O/now.json" || continue
  jq -e --arg b "$old" --argjson ids "$ids" --arg w "$way" '(.boot != $b) == ($w != "killed") and (.pods | length == 9 and all(.ready)) and ($w == "swap" or $w == "killed" or ([.pods[].containers[][0]] - $ids | length) == ([.pods[].containers[]] | length))' "$O/now.json" >/dev/null && break; done
ready=$(now); kill $probe 2>/dev/null; [ -z "$writers" ] || writers=$(jq -n --arg b "$writers" --arg a "$(writing)" '{before: $b, after: $a}'); rm -f "$O/now.json"; sleep "${SETTLE:-120}"; facts > "$O/after.json"
[ "$way" = swap ] && verify=$($vm ssh 'kernel-swap verify --json' 2>/dev/null | tail -1); jq -e . <<< "$verify" >/dev/null 2>&1 || verify='{"result": "no answer"}'
case $way in swap|killed) $vm ssh 'bash /root/left.sh' 2>/dev/null | mark > "$O/left.json";; esac     # a swap too: images that stay behind hold the pods' memory
[ "$way" = killed ] && { said=$(report); killed=$(($(kills) - before)); }
jq -n --argjson t "$trigger" --argjson r "$ready" --arg to "$K" --arg c "0-$((${CPUS:-4} - 1))" --argjson v "$verify" --argjson was "$was" --argjson said "$said" --argjson k "$killed" --argjson w "${writers:-null}" '{trigger: $t, ready: $r, to: $to, cpus: $c, verify: $v, said_before: ($was.When?), said: $said, killed: $k, writers: $w}' | mark > "$O/marks.json"; row
