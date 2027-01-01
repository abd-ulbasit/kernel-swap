# Decides if a run on the k3s node was good, and adds one row to a table. "The pod is Running" is not enough:
# same pod, same container, no added restart, same address, same firewall rules inside the pods, and a client whose one connection went on in the same process without a hole.
# killed: the tool was killed before the jump, so the same kernel must go on with the same pods, and nothing of the swap may be left. Killed early, it has not paused a pod yet, so the count of kills is the proof and not a gap.
# failed: one pod could not be saved, or the disk was full after it. The same as killed, but the pods may be awake again before a client notices, so the proof is the report of the tool and not a gap.
# usage: judge.py <raw folder> <run name> <way: swap|killed|failed|reboot|kexec> <table.csv>
import csv, json, os, sys
WANT = ("coredns", "local-path-provisioner", "memory", "metrics-server", "podinfo", "postgres", "svclb-traefik", "traefik", "valkey")   # fixed here, so a lost pod cannot leave the list
APPS = ("memory", "podinfo", "valkey", "postgres"); HELD = (*APPS, "push"); LONGEST = 90   # s a client may wait at most: after a normal reboot all pods are ready after 45 to 48 s
SLOWEST = 600    # s until all pods are ready again, at most. The slowest run that was ever good is far below it
WATCHED = 115    # s the client must go on after "ready". A pod that came back broken is restarted only after half a minute or more, and run.sh waits 120 s
COLS = "run way result kernels cpus pods_same held_same longest_wait_s outage_s ready_s".split()
SINCE = 1798779600    # 1 January 2027, 05:00 UTC. From then on every file of a run carries the number of the run, and none may be missing. The time tells old from new: a field that a script forgot would make a new run look old
def kind(name): return next((w for w in WANT if name.startswith(w + "-")), name)   # no name in WANT is the start of another
def left_behind(l): return [f"left behind: {k} {l[k]}" for k in ("images", "hold", "criu_tables", "paused", "failed_units", "plan") if l[k]]
ids = lambda f: sorted(c[0].split("//")[-1] for p in f["pods"] for c in p["containers"])
running = lambda f: sorted(o.split()[0] for o in f["output"])     # facts.sh asks the machine itself, not Kubernetes
def one_run(began, run, **files):
    "Do all files come from one run? Those of another run on the same node look just as good."
    if began < SINCE and run is None: return []
    return [f"{k} is from run {v}, marks from {run}" for k, v in files.items() if not v or v != run]
def outages(changes):
    "how long each one lasted, from the first failed attempt to the next that worked"
    out, down = [], None
    for at, works in changes:
        if not works: down = at if down is None else down
        elif down is not None: out.append(at - down); down = None
    return out
def machine(b, a, cpus):
    "What the node itself has to show before and after, whatever happened in between. A run that did not note the machine's CPUs passes None."
    why = []
    for when, f in (("before", b), ("after", a)):
        if cpus is not None and f["cpus"] != cpus: why.append(f"cpus {f['cpus']} {when}, the machine has {cpus}")
        if f["dns"] != "10.43.0.1" or f["web"] != "404": why.append(f"{when}: coredns says {f['dns']}, traefik {f['web']}")      # 404: Traefik answers, and has no page for us
        if not all(o.endswith(" pipe pipe") for o in f["output"]): why.append(f"{when}: output of containers {[o[-20:] for o in f['output'] if not o.endswith(' pipe pipe')]}")
        # One more than Kubernetes lists can be an old database beside the new one, on the same files.
        if running(f) != ids(f): why.append(f"{when}: output of {len(running(f))} running containers, and the pods have {len(ids(f))}, not the same ones")
        if not f["rules"]: why.append(f"{when}: no firewall rules inside the load balancer pod")
    return why
def guarded(look, **known):
    "Odd files must not make a run vanish from the table: there is always a row."
    try: row = look()
    except Exception as e: row = dict(known, result=f"cannot be judged: {type(e).__name__}: {e}"[:300])
    return {k: v.encode(errors="replace").decode() if isinstance(v, str) else v for k, v in row.items()}
def judge(folder, way):
    if way not in ("swap", "killed", "failed", "reboot", "kexec"): raise SystemExit(f"unknown way {way}")
    return guarded(lambda: look(folder, way), way=way)
def look(folder, way):
    d, why = {}, []; stays = way in ("killed", "failed")      # in the old kernel
    for k in ("before", "after", "clients", "marks", "left"):
        if k == "left" and way in ("reboot", "kexec") or k == "left" and way == "swap" and d["marks"]["trigger"] < SINCE and not os.path.exists(f"{folder}/left.json"): continue      # swaps from before it was looked at have no such file
        try:
            with open(f"{folder}/{k}.json") as h: d[k] = json.load(h)
        except (OSError, ValueError): return dict(way=way, result=f"no {k}")
    b, a, c, m = d["before"], d["after"], d["clients"], d["marks"]; t = m["trigger"] - c["start"]
    why += one_run(m["trigger"], m.get("run"), **{k: v.get("run") for k, v in d.items() if k != "marks"})
    if sorted(kind(p["name"]) for p in b["pods"]) != sorted(WANT) or not all(p["ready"] for p in b["pods"]): why.append("not the expected pods before")
    w = m.get("writers") or {}
    if "-busy-" in os.path.basename(folder) and ("writers" in m or m["trigger"] >= SINCE) and (w.get("before"), w.get("after")) != ("active", "inactive"): why.append(f"the eight programs: {w.get('before')} before, {w.get('after')} after")      # swap, reboot and kexec under load are compared, so each must have had the load, and none may have it while its pods start
    keeps = way == "swap" or stays          # the pods live on
    if way == "failed":
        said = m.get("said") or {}; where = "seal: the disk of " if "-full-seal-" in os.path.basename(folder) else "save:"      # the name of the run says what was broken, and the tool has to say the same
        if said.get("When") in (None, m.get("said_before")) or not said.get("Outcome", "").startswith("failed before the jump: " + where): why.append(f"the tool does not report a failed save: {str(said)[:200]}")
    stayed_up = way == "failed" or stays and "killed" in m      # no client had to notice
    if stays:
        if m.get("killed", 1) != 1: why.append(f"{m['killed']} programs were killed, not one")       # older runs did not count
        if a["boot"] != b["boot"]: why.append("another boot")
    elif a["boot"] == b["boot"]: why.append("same boot")
    if "left" in d: why += left_behind(d["left"])     # after a swap only the ID of its boot may be left, and left_behind does not count that
    if way in ("swap", "kexec") and a["kernel"] == b["kernel"]: why.append("same kernel")
    if way in ("swap", "kexec") and a["kernel"] != m["to"]: why.append(f"kernel {a['kernel']}, wanted {m['to']}")
    why += machine(b, a, m["cpus"])
    key = lambda p: json.dumps([p[x] for x in ("ns", "name", "uid", "ip", "ready", "containers")]); same = len({key(p) for p in b["pods"]} & {key(p) for p in a["pods"]})
    if keeps:
        if a["rules"] != b["rules"]: why.append(f"firewall rules inside pods: {len(b['rules'])} became {len(a['rules'])}, or changed")
        if a["log"][:3] != [1, a["log"][1], a["log"][1]] or a["log"][1] < b["log"][1] + 60: why.append(f"log lines [first, last, how many] {b['log']} became {a['log']}")
        for when, f in (("before", b), ("after", a)):       # a lost and a doubled line cancel out in the count. Older facts have no fourth number
            if len(f["log"]) > 3 and f["log"][3]: why.append(f"{f['log'][3]} log lines out of order {when}")
        if way == "swap" and m["verify"].get("result") != "ok": why.append(f"the tool itself says: {str(m['verify'])[:200]}")
        if same != len(WANT) or len(a["pods"]) != len(WANT): why.append(f"pods unchanged {same} of {len(WANT)}, now {len(a['pods'])}")
    elif sorted(kind(p["name"]) for p in a["pods"]) != sorted(WANT) or not all(p["ready"] for p in a["pods"]): why.append("pods not all ready after")
    if not keeps and same: why.append(f"stale status, {same} pods look untouched")
    held = [x for x in HELD if (h := c["held"].get(x)) and not h["error"] and not h["holes"] and h["ids"] == 1 and h["good"] > 50 and h["last"] - h["first"] + 1 == h["good"] and h["last_at"] > c["seconds"] - 5]; waits = []
    for x in held if keeps else ():   # the gap of the swap begins between the command and the moment all pods are ready
        gap = [s for s in c["held"][x]["slow"] if s[0] + s[1] > t and s[0] < m["ready"] - c["start"]]; other = len(c["held"][x]["slow"]) - len(gap[:1])
        if not gap and not stayed_up: why.append(f"{x}: no gap at the swap")
        if other: why.append(f"{x}: slow {other} more times")
        waits += [s[1] for s in gap[:1]]
        if gap and gap[0][1] > LONGEST: why.append(f"{x}: waited {gap[0][1]} s")
    if why and c.get("stalls"): why.append(f"the client's own computer stood still {len(c['stalls'])} times")     # a hint for the reader, never an excuse
    crc = c["held"].get("memory", {}).get("crc")
    if keeps and crc != ["crc-ok", "crc-ok"]: why.append("memory checksum not read before and after" if crc in (None, [], ["crc-ok"]) else "memory checksum not good before and after")
    if keeps and len(held) != len(HELD): why.append(f"held connections {held}")
    if keeps and "push" in held and "memory" in held and c["held"]["push"]["id"] != c["held"]["memory"]["id"]: why.append("the push stream is not from the memory pod's process")
    if way in ("swap", "killed", "failed") and (seen := c["start"] + c["seconds"] - m["ready"]) < WATCHED: why.append(f"the client watched only {round(seen, 1)} s after the pods were ready")
    if (late := m["ready"] - m["trigger"]) > SLOWEST: why.append(f"pods ready only after {round(late, 1)} s")
    outs = []
    for x in APPS:
        every = c["new"].get(x, dict(changes=[]))["changes"]; ch = [s for s in every if s[0] > t]
        # A failure is noted when its attempt began, and it takes up to 10 s to fail. One that was still running at the command belongs to this outage.
        early = [s for s in every if s[0] <= t]
        if early and not early[-1][1] and early[-1][0] > t - 10: ch = early[-1:] + ch
        if stayed_up and not ch and every and every[-1][1]: continue
        if not ch or not ch[-1][1] or ch[0][1]: why.append(f"{x}: new connections {ch[-3:]}"); continue
        stops = outages(ch)
        if keeps and len(stops) > 1: why.append(f"{x}: new connections stopped {len(stops)} times")
        if keeps and max(stops) > LONGEST: why.append(f"{x}: new clients were refused for {round(max(stops), 1)} s")
        if c["new"][x].get("failed_from") == "start": outs.append(max(stops))      # older clients noted the end of the first failure, up to 10 s too late: no number then
    return dict(way=way, result="; ".join(why) or "ok", kernels=f"{b['kernel'].split('-')[0]}>{a['kernel'].split('-')[0]}", cpus=a["cpus"], pods_same=same, held_same=len(held),
                longest_wait_s=max(waits) if waits else "", outage_s=round(max(outs), 1) if outs else "", ready_s=round(m["ready"] - m["trigger"], 1))
if __name__ == "__main__":
    folder, run, way, table = sys.argv[1:5]; row = dict(run=run, **judge(folder, way)); new = not os.path.exists(table)
    with open(table, "a", newline="") as h:
        w = csv.DictWriter(h, COLS, lineterminator="\n"); new and w.writeheader(); w.writerow(row)
    print(row); sys.exit(row["result"] != "ok")
