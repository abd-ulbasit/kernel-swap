#!/bin/bash
# Finish a partial download with 8 parallel ranges, then compare the digest. usage: fetch.sh <file> <url> <sha256>
set -eu
F=$1 U=$2 W=$3; have=$(wc -c < "$F" 2>/dev/null || echo 0); have=$((have)); S=$(curl -sIL -m 20 "$U" | tr -d '\r' | awk 'tolower($1)=="content-length:"{s=$2} END{print s}')
if [ "$have" -lt "$S" ]; then C=$(( (S-have+7)/8 )); P=(); for i in 0 1 2 3 4 5 6 7; do a=$((have+i*C)); b=$((a+C-1)); [ $b -ge "$S" ] && b=$((S-1)); curl -sSfL --retry 8 --retry-all-errors -r $a-$b -o "$F.r$i" "$U" & P+=($!); done
for p in "${P[@]}"; do wait "$p"; done; for i in 0 1 2 3 4 5 6 7; do cat "$F.r$i" >> "$F"; rm -f "$F.r$i"; done; fi
g=$( (shasum -a 256 "$F" 2>/dev/null || sha256sum "$F") | cut -d' ' -f1); [ "$g" = "$W" ] && echo "ok $F" || { echo "WRONG DIGEST $F $g"; exit 1; }
