#!/usr/bin/env python3
# Says what the pods did when the disk with the images and the log stopped answering before the jump, see dead.sh. Adds one row to a table.
# Good means: they went on by themselves while the disk was still dead, soon enough, with the same containers and the same connections, and nothing of the swap is left after the disk came back.
# A disk that is only slow must not be given up: then good means that the tool waited, and reached the jump.
# If this were wrong, pods that wait for ever would look as if they had gone on. So the time is taken from clients outside, and the moment of the disk's end from the machine's console.
# usage: deadjudge.py <raw folder> <version> <table.csv>
import csv, json, os, re, sys
sys.path.insert(0, os.path.dirname(os.path.abspath(__file__)))
from judge import APPS, HELD, SINCE, WANT, guarded, ids, kind, left_behind, machine, one_run
LIMIT = 180      # s. In the code: 120 s until a disk counts as dead, then 10 s each for the way back of the disks, the log and the plan, and a few seconds to wake the pods
# The Go programs that end a connection by themselves when the other side gives no answer, and the pod where the kernel counts it. "push" comes through Traefik.
# Go asks after 15 s of silence and then every 15 s. The ninth question goes out after 135 s or a little later. If the network is still closed then, nobody can save the connection.
OWN_LIMIT, NINTH = dict(podinfo="podinfo", push="traefik"), 135
STRONG = 180     # s a slow disk must have held up the tool, or the run shows nothing
COLS = "run version step what result stood_s dead_s k3s_meanwhile next_swap gave_up lost".split()
def again(changes, at):
    "When did new connections work again after that moment? None: never. They did not stop: that moment."
    last = [c for c in changes if c[0] <= at]
    if last and last[-1][1] and not any(at < c[0] for c in changes): return at
    return next((c[0] for c in changes if c[0] > at and c[1]), None)
def gave_up(app, h, counts, opened):
    "Did a program end this connection after 150 s without an answer, as Go does? Only the kernel's own count in that pod is a proof."
    ended = {when: sum(n for pod, n in (counts.get(when) or {}).items() if kind(pod) == OWN_LIMIT.get(app)) for when in ("before", "after")}
    return bool(h.get("error")) and h.get("ids") == 1 and not h.get("holes") and ended["after"] > ended["before"] and opened is not None and opened - h.get("last_at", 0) >= NINTH
def log_of(text): return text.split("== log\n", 1)[-1].split("== check", 1)[0].splitlines()
def order(lines):
    "The seconds since the boot in front of each step of the last swap must not go back. The steps of k3s' own start come from another process, which may be quicker."
    begin = max((i for i, l in enumerate(lines) if l.endswith(" step check")), default=0)
    times = [float(m[1]) for l in lines[begin:] if (m := re.match(r"(\d+\.\d+) step (?!discard|delete)", l))]
    return times == sorted(times) and len(times) > 5
def judge(folder, version): return guarded(lambda: look(folder, version), version=version)
def look(folder, version):
    d = {}
    for k in ("marks", "before", "after", "clients", "left", "timeouts"):
        try:
            with open(f"{folder}/{k}.json") as h: d[k] = json.load(h)
        except (OSError, ValueError): return dict(version=version, result=f"no {k}")
    with open(f"{folder}/guest.txt", errors="replace") as h: said = h.read()
    with open(f"{folder}/console.txt", errors="replace") as h: console = h.read()
    m, b, a, c = d["marks"], d["before"], d["after"], d["clients"]; why = one_run(m.get("dead", SINCE), m.get("run"), **{k: v.get("run") for k, v in d.items() if k != "marks"})
    if "dead" not in m: return dict(version=version, result="the disk was never stopped")
    at, back = m["dead"] - c["start"], m["back"] - c["start"]; slow = m["what"] == "slow"
    if sorted(kind(p["name"]) for p in b["pods"]) != sorted(WANT) or not all(p["ready"] for p in b["pods"]): why.append("not the expected pods before")
    when = [again(c["new"].get(x, {}).get("changes", []), at) for x in APPS]
    if None in when: stood = None; why.append("new clients were refused to the end")
    else:
        stood = round(max(when) - at, 1)
        if stood < 5: why.append(f"the pods stood still for {stood} s only, so the disk ended too late")
        elif not slow and max(when) >= back: why.append(f"the pods stood still until the disk came back, {stood} s")
        elif not slow and stood > LIMIT: why.append(f"the pods stood still for {stood} s")
    if slow:
        this = console[console.rfind("dead: the disk answers no more"):]
        given_up = "no answer" in said.replace("no answer from the disk of the log for", "")       # that one only says that a line of the log comes later
        if "kernel-swap: step jump" not in this or given_up: why.append("a slow disk was taken for a dead one")
        elif stood is not None and stood < STRONG: why.append(f"the disk was slow for {stood} s only, so this shows nothing")
    if a["boot"] != b["boot"]: why.append("another boot")
    why += machine(b, a, None)
    if ids(a) != ids(b): why.append("not the same containers")
    if a["rules"] != b["rules"]: why.append("other firewall rules inside the pods")
    opened = None if None in when else min(when); own = [x for x in HELD if gave_up(x, c["held"].get(x) or {}, d["timeouts"], opened)]
    lost = []
    for x in HELD:
        h = c["held"].get(x) or {}
        if x in own: continue
        if h.get("error") or h.get("holes") or h.get("ids") != 1 or h.get("last_at", 0) < max(back, 0) + 30:
            lost.append(x)
            if not slow: why.append(f"{x}: the held connection did not go on: {h.get('error') or 'holes, another process or too short'}")      # slow: the bar asks only whether the tool waits
    if c["held"].get("memory", {}).get("crc") != ["crc-ok", "crc-ok"]: why.append("memory checksum not good before and after")
    why += left_behind(d["left"])
    if not order(log_of(said)): why.append("the log is not in order, or is not there")
    refused = "Only a normal reboot is safe now" in said.split("== check", 1)[-1]
    if m["step"] == "jump" and not refused: why.append("a disk did not answer a write, and the next swap would begin all the same")
    return dict(version=version, step=m["step"], what=m["what"], result="; ".join(why) or "ok", stood_s=stood, dead_s=round(back - at, 1), k3s_meanwhile=m.get("k3s", ""), next_swap="refused" if refused else "free", gave_up=" ".join(own), lost=" ".join(lost))
if __name__ == "__main__":
    folder, version, table = sys.argv[1:4]; row = dict(run=os.path.basename(folder.rstrip("/")), **judge(folder, version)); new = not os.path.exists(table)
    with open(table, "a", newline="") as h:
        w = csv.DictWriter(h, COLS, lineterminator="\n"); new and w.writeheader(); w.writerow(row)
    print(row); sys.exit(row["result"] != "ok")
