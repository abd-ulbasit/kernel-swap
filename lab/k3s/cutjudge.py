# Decides if the node came back well from a power cut in the middle of a swap, or from a restore that was killed, and adds one row to a table.
# Good means: a normal boot, every pod started anew and ready, nothing of the swap left, and a database that lost no confirmed commit.
# The danger it looks for is an old image that is restored after the disk moved on. Then a database would go back in time.
# usage: cutjudge.py <raw folder> <run name> <step> <delay s> <table.csv>
import csv, json, os, sys
sys.path.insert(0, os.path.dirname(os.path.abspath(__file__)))
from judge import WANT, kind, left_behind
COLS = "run step delay_s result kernels commits ready_s".split()
def judge(folder):
    d = {}
    for k in ("before", "after", "left", "marks", "db"):
        try:
            with open(f"{folder}/{k}.json") as h: d[k] = json.load(h)
        except (OSError, ValueError): return dict(result=f"no {k}")
    b, a, l, m, db = d["before"], d["after"], d["left"], d["marks"], d["db"]; why = []
    if not m.get("cut"): why.append("the power was never cut")
    if a["boot"] == b["boot"]: why.append("same boot")
    if a["cpus"] != b["cpus"]: why.append(f"cpus {b['cpus']} became {a['cpus']}")
    if sorted(kind(p["name"]) for p in b["pods"]) != sorted(WANT) or not all(p["ready"] for p in b["pods"]): why.append("not the expected pods before")
    if sorted(kind(p["name"]) for p in a["pods"]) != sorted(WANT) or not all(p["ready"] for p in a["pods"]): why.append("pods not all ready after")
    ids = lambda f: {c[0] for p in f["pods"] for c in p["containers"]}
    if ids(b) & ids(a): why.append(f"{len(ids(b) & ids(a))} containers from before the cut")
    if m.get("stays"):                               # a restore that failed: still the boot of the swap, and so the new kernel
        if not l["id"] or a["kernel"] == b["kernel"]: why.append("this is not the boot of the swap")
    elif l["id"]: why.append("this was not a normal boot")
    why += left_behind(l)
    if db["result"] != "ok": why.append(f"database: {db['result']}")
    return dict(result="; ".join(why) or "ok", kernels=f"{b['kernel'].split('-')[0]}>{a['kernel'].split('-')[0]}", commits=db.get("confirmed", ""), ready_s=round(m["ready"] - m["start"], 1))
if __name__ == "__main__":
    folder, run, step, delay, table = sys.argv[1:6]; row = dict(run=run, step=step, delay_s=delay, **judge(folder)); new = not os.path.exists(table)
    with open(table, "a", newline="") as h:
        w = csv.DictWriter(h, COLS, lineterminator="\n"); new and w.writeheader(); w.writerow(row)
    print(row); sys.exit(row["result"] != "ok")
