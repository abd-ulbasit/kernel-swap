# Decides if a run on the k3s node was good, and adds one row to a table. "The pod is Running" is not enough:
# same pod, same container, no added restart, same address, same firewall rules inside the pods, and a client whose one connection went on in the same process without a hole.
# killed: the tool was killed before the jump, so the same kernel must go on with the same pods, and nothing of the swap may be left. Killed early, it has not paused a pod yet, so the count of kills is the proof and not a gap.
# failed: one pod could not be saved. The same as killed, but the pods may be awake again before a client notices, so the proof is the report of the tool and not a gap.
# usage: judge.py <raw folder> <run name> <way: swap|killed|failed|reboot|kexec> <table.csv>
import csv, json, os, sys
WANT = ("coredns", "local-path-provisioner", "memory", "metrics-server", "podinfo", "postgres", "svclb-traefik", "traefik", "valkey")   # fixed here, so a lost pod cannot leave the list
APPS = ("memory", "podinfo", "valkey", "postgres"); HELD = (*APPS, "push"); LONGEST = 90   # s a client may wait at most: after a normal reboot all pods are ready after 45 to 48 s
COLS = "run way result kernels cpus pods_same held_same longest_wait_s outage_s ready_s".split()
def kind(name): return next((w for w in WANT if name.startswith(w + "-")), name)   # no name in WANT is the start of another
def left_behind(l): return [f"left behind: {k} {l[k]}" for k in ("images", "hold", "criu_tables", "paused", "failed_units", "plan") if l[k]]
def judge(folder, way):
    if way not in ("swap", "killed", "failed", "reboot", "kexec"): raise SystemExit(f"unknown way {way}")
    d, why = {}, []; stays = way in ("killed", "failed")      # in the old kernel
    for k in ("before", "after", "clients", "marks") + (("left",) if stays else ()):
        try:
            with open(f"{folder}/{k}.json") as h: d[k] = json.load(h)
        except (OSError, ValueError): return dict(way=way, result=f"no {k}")
    b, a, c, m = d["before"], d["after"], d["clients"], d["marks"]; t = m["trigger"] - c["start"]
    if sorted(kind(p["name"]) for p in b["pods"]) != sorted(WANT) or not all(p["ready"] for p in b["pods"]): why.append("not the expected pods before")
    keeps = way == "swap" or stays          # the pods live on
    if way == "failed":
        said = m.get("said") or {}
        if said.get("When") in (None, m.get("said_before")) or not said.get("Outcome", "").startswith("failed before the jump: save:"): why.append(f"the tool does not report a failed save: {str(said)[:200]}")
    stayed_up = way == "failed" or stays and "killed" in m      # no client had to notice
    if stays:
        if m.get("killed", 1) != 1: why.append(f"{m['killed']} programs were killed, not one")       # older runs did not count
        if a["boot"] != b["boot"]: why.append("another boot")
        why += left_behind(d["left"])
    elif a["boot"] == b["boot"]: why.append("same boot")
    if way in ("swap", "kexec") and a["kernel"] == b["kernel"]: why.append("same kernel")
    if way in ("swap", "kexec") and a["kernel"] != m["to"]: why.append(f"kernel {a['kernel']}, wanted {m['to']}")
    for when, f in (("before", b), ("after", a)):
        if f["cpus"] != m["cpus"]: why.append(f"cpus {f['cpus']} {when}, the machine has {m['cpus']}")
        if f["dns"] != "10.43.0.1" or f["web"] != "404": why.append(f"{when}: coredns says {f['dns']}, traefik {f['web']}")      # 404: Traefik answers, and has no page for us
        if len(f["output"]) != sum(len(p["containers"]) for p in f["pods"]) or not all(o.endswith(" pipe pipe") for o in f["output"]): why.append(f"{when}: output of containers {[o[-20:] for o in f['output'] if not o.endswith(' pipe pipe')]}, {len(f['output'])} looked at")
        if not f["rules"]: why.append(f"{when}: no firewall rules inside the load balancer pod")
    key = lambda p: json.dumps([p[x] for x in ("ns", "name", "uid", "ip", "ready", "containers")]); same = len({key(p) for p in b["pods"]} & {key(p) for p in a["pods"]})
    if keeps:
        if a["rules"] != b["rules"]: why.append(f"firewall rules inside pods: {len(b['rules'])} became {len(a['rules'])}, or changed")
        if a["log"] != [1, a["log"][1], a["log"][1]] or a["log"][1] < b["log"][1] + 60: why.append(f"log lines [first, last, how many] {b['log']} became {a['log']}")
        if way == "swap" and m["verify"].get("result") != "ok": why.append(f"the tool itself says: {str(m['verify'])[:200]}")
        if same != len(WANT) or len(a["pods"]) != len(WANT): why.append(f"pods unchanged {same} of {len(WANT)}, now {len(a['pods'])}")
    elif sorted(kind(p["name"]) for p in a["pods"]) != sorted(WANT) or not all(p["ready"] for p in a["pods"]): why.append("pods not all ready after")
    if not keeps and same: why.append(f"stale status, {same} pods look untouched")
    held = [x for x in HELD if (h := c["held"].get(x)) and not h["error"] and not h["holes"] and h["ids"] == 1 and h["good"] > 50 and h["last_at"] > c["seconds"] - 5]; waits = []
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
    outs = []
    for x in APPS:
        every = c["new"].get(x, dict(changes=[]))["changes"]; ch = [s for s in every if s[0] > t]
        if stayed_up and not ch and every and every[-1][1]: continue
        if not ch or not ch[-1][1] or ch[0][1]: why.append(f"{x}: new connections {ch[-3:]}"); continue
        if c["new"][x].get("failed_from") == "start": outs.append(ch[-1][0] - ch[0][0])      # older clients noted the end of the first failure, up to 10 s too late: no number then
    return dict(way=way, result="; ".join(why) or "ok", kernels=f"{b['kernel'].split('-')[0]}>{a['kernel'].split('-')[0]}", cpus=a["cpus"], pods_same=same, held_same=len(held),
                longest_wait_s=max(waits) if waits else "", outage_s=round(max(outs), 1) if outs else "", ready_s=round(m["ready"] - m["trigger"], 1))
if __name__ == "__main__":
    folder, run, way, table = sys.argv[1:5]; row = dict(run=run, **judge(folder, way)); new = not os.path.exists(table)
    with open(table, "a", newline="") as h:
        w = csv.DictWriter(h, COLS, lineterminator="\n"); new and w.writeheader(); w.writerow(row)
    print(row); sys.exit(row["result"] != "ok")
