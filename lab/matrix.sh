#!/bin/bash
# Runs a list of cases, three times each, on one freshly started machine per CPU count.
# usage: matrix.sh <arch> <machine MiB> <runs> <case>...   case = cpus:podMiB:mode:kind
set -u
R=$(cd "$(dirname "$0")/.." && pwd); A=$1 M=$2 N=$3; shift 3; cur=
for c in "$@"; do IFS=: read -r cpus mb mode kind <<<"$c"
  if [ "$cur" != "$cpus" ]; then "$R/lab/vm.sh" stop; "$R/lab/vm.sh" start "$A" "$cpus" "$M" || exit 1; "$R/lab/vm.sh" waitup "" "${BOOTWAIT:-120}" || exit 1; cur=$cpus
    "$R/lab/vm.sh" put "$R"/lab/guest/*; "$R/lab/vm.sh" ssh "bash /root/units.sh; [ -z '${IMGDIR:-}' ] || bash /root/imgdisk.sh"; fi   # a prepared disk may hold older scripts
  for i in $(seq 1 "$N"); do
    "$R/lab/once.sh" "$A-${cpus}cpu-${mb}m-$mode-${kind:-private}" "$A" "$cpus" "$mb" "$mode" "${kind:-private}" "${MAXWAIT:-150}"
    "$R/lab/vm.sh" ssh true || { echo "machine lost after $c run $i, starting it again"; "$R/lab/vm.sh" stop; "$R/lab/vm.sh" start "$A" "$cpus" "$M"; "$R/lab/vm.sh" waitup "" "${BOOTWAIT:-120}" || exit 1; }
  done
done; "$R/lab/vm.sh" stop
