#!/bin/bash
# Resume the six ranges of the x86 image that were stopped to give the ARM image the link.
set -eu; cd "$(dirname "$0")/../vm/dl"
U=https://mirror.freedif.org/fedora/fedora/linux/releases/45/Cloud/x86_64/images/Fedora-Cloud-Base-Generic-45-1.4.x86_64.qcow2; F=Fedora-Cloud-Base-Generic-45-1.4.x86_64.qcow2; S=606732288; C=101122048; P=()
for i in 0 1 2 3 4 5; do h=$(( $(wc -c < x.part$i) )); a=$((i*C+h)); b=$((i*C+C-1)); [ $b -ge $S ] && b=$((S-1)); [ $a -gt $b ] && continue; ( curl -sSfL --retry 8 --retry-all-errors -r $a-$b "$U" -o x.add$i && cat x.add$i >> x.part$i && rm -f x.add$i ) & P+=($!); done
for p in "${P[@]}"; do wait "$p"; done
cat x.part0 x.part1 x.part2 x.part3 x.part4 x.part5 > "$F"; W=$(grep "$F)" Fedora-Cloud-45-1.4-x86_64-CHECKSUM | awk '{print $NF}'); g=$(shasum -a 256 "$F" | cut -d' ' -f1)
[ "$g" = "$W" ] && { echo ok; rm -f x.part0 x.part1 x.part2 x.part3 x.part4 x.part5; } || echo "WRONG DIGEST $g"
