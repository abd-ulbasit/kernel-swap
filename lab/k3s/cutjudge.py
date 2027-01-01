# Decides if the node came back well from a power cut in the middle of a swap, or from a restore that was killed, and adds one row to a table.
# Good means: a normal boot, every pod started anew and ready, nothing of the swap left, and a database that lost no confirmed commit.
# The danger it looks for is an old image that is restored after the disk moved on. Then a database would go back in time.
# A run also has to show that it tested what its name says: a writer that still wrote, and the step that was really interrupted.
# The step "wrote-<step>" stops the tool there, after the traffic is open and before the images are deleted, lets the database move on, and cuts.
# usage: cutjudge.py <raw folder> <run name> <step> <delay s> <table.csv>
import csv, json, os, re, sys
sys.path.insert(0, os.path.dirname(os.path.abspath(__file__)))
from judge import SINCE, WANT, guarded, ids, kind, left_behind, machine, one_run, running
COLS = "run step delay_s result kernels commits ready_s".split()
PAUSABLE = ("nudge", "mark-done")    # the steps between "open" and "delete"
RESTORE = "boot-hold read-plan mark-used modules settings state flannel mounts tmpfs binds network forwarding iptables conntrack sandboxes pod-settings containers cgroups wake compare".split()
WRITING = 5                          # s: where the writer should be busy at the cut, its last commit is at most this old
def text(folder, name):
    "a file that older runs may lack"
    try:
        with open(f"{folder}/{name}", errors="replace") as h: return h.read()
    except FileNotFoundError: return None
def console(folder, step):
    "The steps the machine's console shows, oldest first. After a kill the tool goes on, and what it does then was not interrupted."
    t = text(folder, "console-before.txt")
    if t is None: return None
    kills = [x.start() for x in re.finditer(r"kill9: \S+ killed at step", t)]
    if step.startswith(("killed-", "failed-")) and kills: t = t[:kills[-1]]
    return re.findall(r"kernel-swap: step (\S+)", t)
def reached(folder, step, steps, label):
    "Did the run interrupt the step that its name says? The step after it may have begun already: some lie 1 ms apart."
    if label in steps and steps[::-1].index(label) <= 1: return True
    # The console can lose a line. After a kill, the line of the kill proves that the step began: then only no later one may show in this boot.
    boot = steps[len(steps) - steps[::-1].index("early-hold"):] if "early-hold" in steps else []
    if not step.startswith(("killed-", "failed-")) or label in boot or label not in RESTORE or f"killed at step {label}" not in (text(folder, "console-before.txt") or ""): return False
    return all(s not in RESTORE or RESTORE.index(s) <= RESTORE.index(label) for s in boot)
def writer(folder, m, step):
    "Why the writer proves nothing, or nothing. Runs from before it noted times have no writer.json, and their writer.txt is empty."
    if step.startswith(("failed-", "killed-")): return []      # there the machine restarts under the writer
    if "cpus" not in m:                                          # marks with cpus are newer than writer.json
        said = (text(folder, "writer.txt") or "").strip()
        return [f"the writer stopped by itself: {said[:200]}"] if said else []
    t = text(folder, "writer.json")
    if t is None: return ["no writer.json"]
    w, cut = json.loads(t), m.get("cut")
    if cut is None: return []
    if w["stopped"] and w["at"] < cut: return [f"the writer stopped by itself {round(cut - w['at'], 1)} s before the cut: {w['stopped'][:200]}"]
    if (step == "after" or step.startswith("wrote-")) and (w["last"] is None or cut - w["last"] > WRITING):
        return [f"the writer's last commit was {'never' if w['last'] is None else str(round(cut - w['last'], 1)) + ' s before the cut'}"]
    return []
def wrote(m, confirmed, steps, at):
    w = m.get("wrote") or {}; why = []
    if at not in PAUSABLE: why.append(f"only nudge and mark-done lie between open and delete, not {at}")
    if w.get("paused") is None or w.get("at_cut") is None: why.append("the commits before the jump and at the cut were not noted")
    else:
        if w["at_cut"] != confirmed: why.append(f"the commits at the cut {w['at_cut']}, db.json {confirmed}")
        if (after := confirmed - w["paused"]) < 20: why.append(f"only {after} commits confirmed after open, that proves nothing")     # traffic is blocked until "open"
    if not w.get("images"): why.append(f"no images seen on disk before the cut ({w.get('images')})")
    if steps is not None:
        this = steps[len(steps) - steps[::-1].index("jump"):] if "jump" in steps else []
        if "open" not in this or at not in this: why.append(f"the console does not show open and {at} after the jump")
        if "delete" in this: why.append("step delete had begun, the images may be gone")
    return why
def judge(folder, step=None):
    "step: the name of the run, as cut.sh got it. Without it nothing that depends on it is looked at."
    return guarded(lambda: look(folder, step))
def look(folder, step):
    d = {}
    for k in ("before", "after", "left", "marks", "db", "confirmed"):
        try:
            with open(f"{folder}/{k}.json") as h: d[k] = json.load(h)
        except (OSError, ValueError): return dict(result=f"no {k}")
    b, a, l, m, db, confirmed = d["before"], d["after"], d["left"], d["marks"], d["db"], d["confirmed"]; why = []
    numbers = dict(db=db, confirmed=confirmed, writer=json.loads(text(folder, "writer.json") or "{}")) if m["start"] >= SINCE else {}      # older ones carry none
    if isinstance(confirmed, dict): confirmed = confirmed["confirmed"]
    said = re.match(r"run (\S+)\n", text(folder, "console-before.txt") or "")
    why += one_run(m["start"], m.get("run"), before=b.get("run"), after=a.get("run"), left=l.get("run"), console=said and said[1], **{k: v.get("run") if isinstance(v, dict) else None for k, v in numbers.items()})
    if not m.get("cut"): why.append("the power was never cut")
    if a["boot"] == b["boot"]: why.append("same boot")
    cpus = m.get("cpus")
    if a["cpus"] != b["cpus"]: why.append(f"cpus {b['cpus']} became {a['cpus']}")      # older runs noted no number of the machine, only this compares them
    if sorted(kind(p["name"]) for p in b["pods"]) != sorted(WANT) or not all(p["ready"] for p in b["pods"]): why.append("not the expected pods before")
    if sorted(kind(p["name"]) for p in a["pods"]) != sorted(WANT) or not all(p["ready"] for p in a["pods"]): why.append("pods not all ready after")
    why += machine(b, a, cpus)
    if set(ids(b)) & set(ids(a)): why.append(f"{len(set(ids(b)) & set(ids(a)))} containers from before the cut")
    if still := set(ids(b)) & set(running(a)): why.append(f"{len(still)} containers from before the cut still run")
    if m.get("stays"):                               # a restore that failed: still the boot of the swap, and so the new kernel
        if not l["id"] or a["kernel"] == b["kernel"]: why.append("this is not the boot of the swap")
    elif l["id"]: why.append("this was not a normal boot")
    why += left_behind(l)
    if db["result"] != "ok": why.append(f"database: {db['result']}")
    elif db["found"] not in (db["confirmed"], db["confirmed"] + 1): why.append(f"db.json says ok, but confirmed {db['confirmed']}, found {db['found']}")
    if db["confirmed"] != confirmed: why.append(f"confirmed.json says {confirmed}, db.json {db['confirmed']}")
    if step is not None:
        why += writer(folder, m, step)
        steps = console(folder, step); label = re.sub("^(killed|failed|wrote)-", "", step)
        if steps is None: why.append("no console-before.txt")
        elif step == "after":
            this = steps[len(steps) - steps[::-1].index("jump"):] if "jump" in steps else []
            if "mark-done" not in this or this[-3:] != ["close-pipes", "discard", "delete"] or "abort" in this: why.append("the label says after, but the swap did not end")      # one step more would be the next swap
        elif not reached(folder, step, steps, label): why.append(f"the label says {label}, but the swap had reached {steps[-1] if steps else 'no step'}")
        if step.startswith("wrote-"): why += wrote(m, db["confirmed"], steps, label)
    return dict(result="; ".join(why) or "ok", kernels=f"{b['kernel'].split('-')[0]}>{a['kernel'].split('-')[0]}", commits=db.get("confirmed", ""), ready_s=round(m["ready"] - m["start"], 1))
if __name__ == "__main__":
    folder, run, step, delay, table = sys.argv[1:6]; row = dict(run=run, step=step, delay_s=delay, **judge(folder, step)); new = not os.path.exists(table)
    steps = console(folder, step)
    if steps:                                    # kept beside the run, so that the table keeps its columns
        with open(f"{folder}/reached.txt", "w") as h: h.write(steps[-1] + "\n")
    with open(table, "a", newline="") as h:
        w = csv.DictWriter(h, COLS, lineterminator="\n"); new and w.writeheader(); w.writerow(row)
    print(row, f"last step on the console: {steps[-1] if steps else 'none'}"); sys.exit(row["result"] != "ok")
