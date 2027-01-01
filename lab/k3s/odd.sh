#!/bin/bash
# One swap with pods that keep something unusual: semaphores, deleted files, settings of their own. lab/guest/odd.yaml names them.
# They are not among the nine pods of every run, because a pod that keeps its settings tells nothing about how long a swap takes.
# usage: odd.sh [name]   needs lab/vm.sh started, lab/k3s/node.sh done inside. Exit 1 if one container is not as before. Its output is the record
set -u; vm=${VM:-$(cd "$(dirname "$0")/.." && pwd)/vm.sh}
boot() { timeout 20 "$vm" ssh 'cat /proc/sys/kernel/random/boot_id' 2>/dev/null; }
echo "run ${GITHUB_RUN_ID:-local}, $($vm ssh 'uname -rm; sha256sum < /usr/local/bin/kernel-swap | cut -c1-12' | tr '\n' ' ')"; $vm ssh 'bash /root/odd.sh down'
$vm ssh "bash /root/odd.sh up ${1:-}" || { echo "BAD  the pods do not start"; exit 1; }
# The longer a restore takes, the longer two pods that talk to each other could be silent afterwards. So that run gets a slow one.
[ "${1:-}" != talk ] || $vm ssh 'bash /root/kill9.sh boot compare 9 pause'
old=$(boot); $vm ssh 'to=$(case $(uname -r) in 7.2.*) ls /lib/modules | grep ^7.3;; *) ls /lib/modules | grep ^7.2;; esac | head -1); nohup kernel-swap swap --to $to > /root/swap.out 2>&1 < /dev/null &'
for _ in $(seq 1 180); do sleep 1; new=$(boot); [ -n "$new" ] && [ "$new" != "$old" ] && $vm ssh 'k3s kubectl get --raw /readyz' > /dev/null 2>&1 && break; done
sleep 30; $vm ssh 'bash /root/odd.sh look'; code=$?
[ "${1:-}" != talk ] || $vm ssh 'dmesg | grep "kill9: kernel-swap paused for"' || { echo "BAD  the restore was not slow, so this run shows nothing"; code=1; }
[ $code = 0 ] || $vm ssh 'cat /root/swap.out; tail -40 /var/lib/kernel-swap-log/log.txt' | cut -c1-400
$vm ssh 'bash /root/odd.sh down'; exit $code
