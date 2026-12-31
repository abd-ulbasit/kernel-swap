# Fails unless every expected case has at least N good runs and no bad one. usage: enough.py <runs.csv> <N> <arch> <case>...
# The expected cases are given again here, so a case that never ran cannot pass by being absent.
import collections, csv, sys
n, arch = int(sys.argv[2]), sys.argv[3]; good, bad = collections.Counter(), collections.Counter()
with open(sys.argv[1]) as h:
    for r in csv.DictReader(h): (good if r["result"] == "ok" else bad)[tuple(r[x] for x in ("arch", "cpus", "pod_mib", "mode", "memory"))] += 1
want = [(arch, *c.split(":")) for c in sys.argv[4:]]
for k in sorted(set(want) | set(good) | set(bad)): print(*k, "good", good[k], "bad", bad[k])
short = [k for k in want if good[k] < n or bad[k]]; sys.exit(f"not enough good runs: {short}" if short or not want else 0)
