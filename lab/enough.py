# Fails unless every case in the table has at least N good runs and no bad one. usage: enough.py <runs.csv> <N>
import collections, csv, sys
good, bad = collections.Counter(), collections.Counter()
for r in csv.DictReader(open(sys.argv[1])):
    k = tuple(r[x] for x in ("arch", "cpus", "pod_mib", "mode", "memory")); (good if r["result"] == "ok" else bad)[k] += 1
short = [k for k in good.keys() | bad.keys() if good[k] < int(sys.argv[2]) or bad[k]]
for k in sorted(good.keys() | bad.keys()): print(*k, "good", good[k], "bad", bad[k])
sys.exit("not enough good runs: " + str(short) if short or not good else 0)
