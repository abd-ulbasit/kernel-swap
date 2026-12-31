#!/bin/bash
# Runs in the machine: what a swap left behind, as JSON. After a power cut and a normal boot all of it must be gone.
D=/var/lib/kernel-swap; R="$(ls /var/lib/rancher/k3s/data/current/bin/runc) --root /run/containerd/runc/k8s.io"
images=$(find "$D" -name '*.img' 2>/dev/null | wc -l); hold=$(nft list tables | grep -c kernel_swap); criu=0
for n in /run/netns/*; do [ -e "$n" ] && criu=$((criu + $(nsenter --net="$n" nft list tables | grep -c CRIU))); done
paused=$($R list -f json | jq '[.[]? | select(.status == "paused")] | length')
units=$(systemctl list-units --state=failed --no-legend --plain | awk '/kernel-swap|k3s/ {print $1}' | jq -Rsc 'split("\n") | map(select(. != ""))')
plan=$(for f in plan.json used done; do [ -e "$D/$f" ] && echo $f; done | jq -Rsc 'split("\n") | map(select(. != ""))')
jq -nc --argjson i "$images" --argjson h "$hold" --argjson c "$criu" --argjson p "$paused" --argjson u "$units" --argjson l "$plan" --arg id "$(grep -o 'kernelswap.id=[^ ]*' /proc/cmdline)" \
  '{images: $i, hold: $h, criu_tables: $c, paused: $p, failed_units: $u, plan: $l, id: $id}'
