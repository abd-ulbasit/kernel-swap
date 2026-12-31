#!/bin/bash
# Runs a series on one node, in order, and goes on after a bad run. Exit 1 if one was bad.
# usage: series.sh <run>...   a run is: reboot | kexec | swap | swap*10 | busy | plain | cut:<step> | cut:<step>:<delay s>
# busy: a swap while other programs keep the disk of the node busy. plain: a bare "kexec -e" on a busy disk, see plain.sh.
# Rows go to out/k3s.csv and out/cuts.csv, raw files to out/raw-k3s and out/raw-cuts. For cuts see ARGS in cut.sh.
set -u; H=$(cd "$(dirname "$0")" && pwd); O=${OUT:-$PWD/out}; mkdir -p "$O"; bad=0; todo=()
for x in "$@"; do
  case $x in
    reboot|kexec|swap|busy|plain) todo+=("$x");;
    swap\*[1-9]|swap\*[1-9][0-9]) for ((n=${x#*\*}; n>0; n--)); do todo+=(swap); done;;
    cut:[a-z]*) todo+=("$x");;
    *) echo "unknown run '$x'" >&2; exit 2;;
  esac
done
for x in "${todo[@]}"; do
  case $x in
    cut:*) IFS=: read -r _ step delay <<< "$x"; RAW=$O/raw-cuts CSV=$O/cuts.csv "${CUT:-$H/cut.sh}" "$step" "${delay:-0}" || bad=1;;
    plain) RAW=$O/raw-plain CSV=$O/plain.csv "$H/plain.sh" || bad=1;;
    *) RAW=$O/raw-k3s CSV=$O/k3s.csv "${RUN:-$H/run.sh}" "$x" || bad=1;;
  esac
done
for f in "$O"/k3s.csv "$O"/cuts.csv "$O"/plain.csv; do [ -f "$f" ] && cat "$f"; done; exit $bad
