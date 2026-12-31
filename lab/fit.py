# Stop rule 2: what would 8 GB take? Fits a line to the middle time of every size but the largest, and uses it to predict the largest.
# If that guess is off by more than 15% it prints no 8 GB figure and fails: a line that misses at 2 GB says nothing about 8.
# usage: fit.py <runs.csv> <arch> <cpus> <mode> <memory> [column, default down_s: how long the machine was away. The client waits in doubling steps, so its wait fits no line]
import csv, statistics, sys
arch, cpus, mode, mem = sys.argv[2:6]; col = sys.argv[6] if len(sys.argv) > 6 else "down_s"; by = {}
with open(sys.argv[1]) as h:
    for r in csv.DictReader(h):
        if r["result"] == "ok" and (r["arch"], r["cpus"], r["mode"], r["memory"]) == (arch, cpus, mode, mem): by.setdefault(int(r["pod_mib"]), []).append(float(r[col]))
sizes = sorted(by); few = [s for s in sizes if len(by[s]) < 3]
for s in sizes: print(f"{s} MiB: {col} middle {statistics.median(by[s]):.2f}, from {min(by[s]):.2f} to {max(by[s]):.2f}, {len(by[s])} runs")
if len(sizes) < 3 or few: print(f"needs 3 good runs at 3 sizes or more, short at {few or sizes}"); sys.exit(1)
b, a = statistics.linear_regression(sizes[:-1], [statistics.median(by[s]) for s in sizes[:-1]]); big = sizes[-1]
real = statistics.median(by[big]); guess = a + b * big; miss = abs(guess - real) / real
print(f"line: {a:.2f} s + {b * 1024:.2f} s per GiB; predicts {guess:.2f} s at {big} MiB, measured {real:.2f} s, misses by {miss:.0%}")
if miss > .15: print("too far off, so no figure for larger pods"); sys.exit(1)
print(f"8192 MiB: {a + b * 8192:.1f} s if the line holds that far")
