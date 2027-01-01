#!/bin/bash
# Runs in the machine: how many connections the kernel ended in each pod's own network because the other side gave no answer for too long, as JSON.
# Each pod has one container "pause", and the numbers belong to the network, not to the program.
set -u; ROOT=${ROOT:-}
for d in "$ROOT"/run/k3s/containerd/io.containerd.runtime.v2.task/k8s.io/*; do
  p=$(cat "$d/init.pid" 2> /dev/null) && [ "$(cat "$ROOT/proc/$p/comm" 2> /dev/null)" = pause ] || continue
  n=$(awk '$1 != "TcpExt:" { next } !c { for (i = 2; i <= NF; i++) if ($i == "TCPAbortOnTimeout") c = i; next } { print $c; exit }' "$ROOT/proc/$p/net/netstat")
  echo "$(jq -r '.annotations["io.kubernetes.cri.sandbox-name"]' "$d/config.json") $n"
done | jq -Rnc '[inputs | split(" ") | {(.[0]): (.[1] | tonumber)}] | add // {}'
