#!/bin/bash
# Rebuild results/runs.csv from the raw folders with today's judge. The raw files are the evidence, the table is only a view of them.
set -eu
R=$(cd "$(dirname "$0")/.." && pwd); PY=/opt/homebrew/bin/python3; [ -x "$PY" ] || PY=python3
T=$(mktemp -d); for d in $(ls -d "$R"/results/raw/*cpu-*m-*-*-* | sort -V); do
  n=$(basename "$d"); [[ $n =~ ^(aarch64|x86_64)-([0-9]+)cpu-([0-9]+)m-([a-z]+)-(private|shared)-([0-9]+)$ ]] || continue; [ -e "$d/RUNNING" ] && { echo "skipped, still running or killed: $n" >&2; continue; }
  "$PY" -I "$R/lab/phases.py" "$d" "$n" "${BASH_REMATCH[@]:1:5}" "$T/runs.csv" >/dev/null; done
mv "$T/runs.csv" "$R/results/runs.csv"; rmdir "$T"; cut -d, -f1-7 "$R/results/runs.csv"
