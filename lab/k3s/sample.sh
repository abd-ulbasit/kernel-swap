#!/bin/bash
# Runs in the machine: copies what the tool's parsers read into /root/sample.tar, as test data. Usage in tests: internal/node/testdata.
set -u; PATH=$PATH:/var/lib/rancher/k3s/data/current/bin:/var/lib/rancher/k3s/data/current/bin/aux
T=/run/k3s/containerd/io.containerd.runtime.v2.task/k8s.io; S=/root/sample; rm -rf $S; mkdir -p $S/tree$T $S/cmd; cd /
for d in $T/*; do i=$(basename "$d"); p=$(cat "$d/init.pid"); mkdir -p "$S/tree$T/$i" "$S/tree/proc/$p"; cp "$d"/{config.json,init.pid,bootstrap.json,options.json} "$S/tree$T/$i/"; cp "/proc/$p/cgroup" "/proc/$p/mountinfo" "$S/tree/proc/$p/"
  for q in $(cat /proc/"$p"/task/*/children 2>/dev/null) "$p"; do mkdir -p "$S/tree/proc/$q"; cat "/proc/$q/status" > "$S/tree/proc/$q/status"; cat "/proc/$q/cmdline" > "$S/tree/proc/$q/cmdline"; done
  c=/sys/fs/cgroup$(cut -d: -f3 "/proc/$p/cgroup"); while [ "$c" != /sys/fs/cgroup ]; do mkdir -p "$S/tree$c"; for f in cpu.weight cpu.max cpu.idle memory.max memory.high memory.low memory.min memory.swap.max pids.max cpuset.cpus cpuset.mems cgroup.procs; do [ -e "$c/$f" ] && cat "$c/$f" > "$S/tree$c/$f"; done; c=$(dirname "$c"); done; done
mkdir -p $S/tree/proc/self; cat /proc/self/mountinfo > $S/tree/proc/self/mountinfo
find /run/k3s/containerd/io.containerd.grpc.v1.cri -type p > $S/cmd/pipes.txt
for n in /run/netns/*; do n=${n##*/}; nsenter --net=/run/netns/$n ss -H -O -t -a -n -i -M > $S/cmd/ss-mptcp.$n.txt; nsenter --net=/run/netns/$n ss -H -O -t -a -n -i > $S/cmd/ss.$n.txt; nsenter --net=/run/netns/$n ip -j addr > $S/cmd/addr.$n.json; nsenter --net=/run/netns/$n ip -j route > $S/cmd/route.$n.json; done
conntrack -L -o save > $S/cmd/conntrack-save.txt 2>/dev/null; conntrack -L > $S/cmd/conntrack.txt 2>/dev/null; iptables-save > $S/cmd/iptables-save.txt; ip -j addr > $S/cmd/addr.host.json
tar -C $S -cf /root/sample.tar .; du -sh $S; ls $S/cmd | wc -l
