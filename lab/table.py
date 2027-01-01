# Writes the result tables into a document from the CSV files, each between "<!-- NAME -->" and "<!-- end -->". So no number is typed by hand.
# NAME: table (one program), k3s and short (the whole command on a k3s node), rule (may a swap be called quicker?), cuts (power cuts), bad (every run that was not good).
# k3s, short and cuts show the runs of one version of the tool, VERSION. k3s_earlier and cuts_earlier show all others, each version in rows of its own, so no run disappears and no number mixes versions or processors.
# k3s_repaired and cuts_repaired: the same for REPAIRED, which was measured in a small series after that. prepare_cut: power cuts right after "prepare". dead: a disk that stops answering. Both compare the two.
# usage: table.py <document> [check]
# check: fail if the document is not up to date
import collections, csv, functools, json, os, re, sys
R = os.path.join(os.path.dirname(os.path.abspath(__file__)), "..", "results")
VERSION = "9f3f9d8"
REPAIRED = "790d4f6"
MODES = dict(disk="written, read back at once", lazy="read back on demand", direct="past the page cache", lazydirect="past the page cache, on demand", prelazy="copied ahead, then only changes")
WAYS = dict(reboot="normal reboot", kexec="`kexec`, nothing saved", swap="**swap**", **{"busy-reboot": "reboot while eight programs write to the disk", "busy-kexec": "`kexec` while eight programs write to the disk"}, **{"busy-after": "**swap** while eight programs write to the disk, right after a change without load", "busy": "**swap** while eight programs write to the disk, others: first on the machine, or after a run under load"}, kill="tool killed with `kill -9` before the jump", fail="one pod cannot be saved: CRIU is killed", full="one pod cannot be saved: the disk is full")
def rows(name):
    with open(os.path.join(R, name), newline="") as h: return list(csv.DictReader(h))
def chosen(name, which):
    "which: False, the runs of VERSION. True, those of all versions before it. Or the name of one version"
    return [r for r in rows(name) if (r["version"] not in (VERSION, REPAIRED) if which is True else r["version"] == (which or VERSION))]
def grouped(rs, key):
    g = collections.OrderedDict()
    for r in rs: g.setdefault(key(r), []).append(r)
    return g.items()
def span(rs, col):
    v = sorted(float(r[col]) for r in rs if r[col] != ""); lo, hi = (f"{v[0]:.1f}", f"{v[-1]:.1f}") if v else ("", "")
    return (lo if lo == hi else f"{lo} to {hi}") + (f" ({len(v)} runs)" if 0 < len(v) < len(rs) else "")      # older runs lack some numbers
def good(rs): return [r for r in rs if r["result"] == "ok"]
def refused(rs):
    "A slow run can be bad for just that reason, so its time has to stay in sight"
    bad = span([r for r in rs if r["result"] != "ok" and r["outage_s"]], "outage_s"); return span(good(rs), "outage_s") + (("; " if good(rs) and span(good(rs), "outage_s") else "") + f"bad: {bad}" if bad else "")
def table():
    out = ["| Processor | CPUs | Pod memory | Images | Good runs | Away (s) | Client waited (s) | Save (s) | Restore (s) | Raw |", "|---|---|---|---|---|---|---|---|---|---|"]
    for name, raw, disk in (("runs.csv", "raw", "own disk"), ("runs-1gb.csv", "raw-1gb", "disk held at 1 GB/s")):
        rs = sorted(rows(name), key=lambda r: (r["arch"], list(MODES).index(r["mode"]), int(r["cpus"]), int(r["pod_mib"])))
        for (arch, cpus, mb, mode, mem), rs in grouped(rs, lambda r: (r["arch"], r["cpus"], r["pod_mib"], r["mode"], r["memory"])):
            ok = good(rs)
            out.append(f"| {arch} | {cpus} | {int(mb):,} MiB | {disk}, {MODES[mode]} | {len(ok)} of {len(rs)} | {span(ok, 'down_s')} | {span(ok, 'pause_s')} | {span(ok, 'save_s')} | {span(ok, 'restore_s')} | [{raw}](../results/{raw}) |")
    return "\n".join(out)
def arch(r): return r["run"].split("-")[0]
def order(rs):
    "the versions as they came into the CSV, and in each one x86 first"
    seen = list(dict.fromkeys(r["version"] for r in rs)); return lambda r: (seen.index(r["version"]), arch(r) != "x86_64")
def lead(r, earlier): return "" if earlier is not True else f"| {r['version'] if r['version'] == 'earlier' else '`' + r['version'] + '`'} "
def header(names, earlier): names = ["Version"] * (earlier is True) + names; return ["| " + " | ".join(names) + " |", "|---" * len(names) + "|"]
def kind(r): return re.match("[^-]*-(busy-reboot|busy-kexec|[^-]*)", r["run"])[1]          # x86_64-kill-save-1-1: the column "way" calls a busy swap just "swap"
def way(r): return "busy-after" if kind(r) == "busy" and (b := before(r)) and kind(dict(run=b)) in ("swap", "reboot", "kexec") else kind(r)
def load(path):
    with open(path) as h: return json.load(h)
@functools.cache
def boots(folder):
    "of each run in k3s.csv: the boot it began in, the boot it ended in, and when it began. Runs that lack one of the files are left out"
    out = {}
    for r in rows("k3s.csv"):
        try: b, a, m = (load(f"{folder}/{r['run']}/{k}.json") for k in ("before", "after", "marks"))
        except (OSError, ValueError): continue
        if all(isinstance(x, dict) for x in (a, b, m)) and m.get("trigger"): out[r["run"]] = b.get("boot"), a.get("boot"), m["trigger"]
    return out
def before(r):
    "The run that came just before on the same machine: it ended in the boot in which this one begins. A kill changes no boot, so there can be several, and the last one counts. None: nothing ran before, or a file is missing"
    b = boots(os.path.join(R, "raw-k3s")); me = b.get(r["run"])
    return max((x for x in b if me and b[x][1] == me[0] and b[x][2] < me[2]), key=lambda x: b[x][2], default=None)
def short(): return k3s(ways=("reboot", "kexec", "swap", "busy-reboot", "busy-kexec", "busy", "busy-after"))
def held(ok):
    "a good run that should keep connections kept all it had. That was four in the first runs, and five since"
    n = collections.Counter(int(r["held_same"]) for r in ok)
    return ", ".join(f"{k} of 5" if k in (0, 5) else f"in {v} older run{'s' * (v > 1)} {k} of {k}" for k, v in sorted(n.items(), reverse=True))
def k3s(ways=WAYS, earlier=False):
    out = header(["Processor", "Way", "Good runs", "Pods untouched", "Open connections kept", "A new client was refused for (s)", "An open one waited (s)", "All pods ready after (s)"], earlier)
    if new := {way(r) for r in rows("k3s.csv")} - set(WAYS): sys.exit(f"k3s.csv has runs of a kind without a name in WAYS: {new}")      # or they would be missing without a word
    rs = [r for r in chosen("k3s.csv", earlier) if way(r) in ways]; place = order(rs); rs.sort(key=lambda r: (*place(r), list(WAYS).index(way(r))))
    for (_, cpu, w), rs in grouped(rs, lambda r: (r["version"], arch(r), way(r))):
        ok = good(rs); pods = sorted({r["pods_same"] for r in ok})
        out.append(lead(rs[0], earlier) + f"| {cpu} | {WAYS[w]} | {len(ok)} of {len(rs)} | {' or '.join(pods) + ' of 9' if ok else ''} | {held(ok)} | {refused(rs)} | {span(ok, 'longest_wait_s')} | {span(ok, 'ready_s')} |")
    return "\n".join(out)
def k3s_earlier(): return k3s(earlier=True)
def k3s_repaired(): return k3s(earlier=REPAIRED)
NEVER = float("inf")
def word(swaps, others):
    "the rule of docs/FINAL-SERIES.md: how many swaps were below the quickest of the others, and what may be said"
    q = min(others); n = sum(t < q for t in swaps); return n, "quicker" if n == len(swaps) else "often quicker" if 2 * n > len(swaps) else "not quicker"
def times(w): return [float(r["outage_s"]) if r["outage_s"] else NEVER for r in chosen("k3s.csv", False) if arch(r) == "x86_64" and way(r) == w]
def said(ts):
    v = sorted(t for t in ts if t < NEVER); lo, hi = (f"{v[0]:.1f}", f"{v[-1]:.1f}") if v else ("", "")
    return (lo if lo == hi else f"{lo} to {hi}") + (f", and {len(ts) - len(v)} without a time, which counts as slowest" if len(v) < len(ts) else "")
def rule():
    out = header(["Swaps", "Against", "A swap refused new clients for (s)", "The other (s)", "Swaps below the quickest of the others", "Word"], False)
    for name, s, load in (("without load", "swap", ""), ("under load, right after a change without load", "busy-after", "busy-"), ("under load, others", "busy", "busy-")):
        for o in ("reboot", "kexec"):
            a, b = times(s), times(load + o)
            if a and b: n, w = word(a, b); out.append(f"| {name} | {WAYS[o].split(',')[0].replace('normal ', '')} | {said(a)} | {said(b)} | {n} of {len(a)} | **{w}** |")
    return "\n".join(out)
def bad():
    out = ["| Run | What the judge said |", "|---|---|"]
    for table, raw in (("k3s.csv", "raw-k3s"), ("cuts.csv", "raw-cuts")):
        for r in rows(table):
            if r["result"] != "ok": out.append(f"| [{r['run']}](../results/{raw}/{r['run']}) | {r['result'].replace('|', '/')[:300]} |")
    return "\n".join(out)
def cuts_earlier(): return cuts(True)
def cuts_repaired(): return cuts(REPAIRED)
def cuts(earlier=False):
    out = header(["Processor", "The power goes at step", "Delay (s)", "Good runs", "Confirmed writes, all kept", "All pods ready after (s)"], earlier); rs = chosen("cuts.csv", earlier); rs.sort(key=order(rs))
    for (_, cpu, step, delay), rs in grouped(rs, lambda r: (r["version"], arch(r), r["step"], r["delay_s"])):
        ok = good(rs); kind, _, at = step.partition("-"); step = f"none: `kill -9` of the tool at `{at}`" if kind == "killed" else f"none: CRIU is killed at `{at}`, so one pod cannot be restored" if kind == "failed" else f"`{at}`, after the database wrote on for a while" if kind == "wrote" else "`after`: a finished swap" if step == "after" else f"`{step}`"; n = sorted(int(r["commits"]) for r in ok)
        out.append(lead(rs[0], earlier) + f"| {cpu} | {step} | {delay} | {len(ok)} of {len(rs)} | {'' if not n else n[0] if n[0] == n[-1] else f'{n[0]} to {n[-1]}'} | {span(ok, 'ready_s')} |")
    return "\n".join(out)
def who(r): return "repaired" if r["version"] in ("this", REPAIRED) else "old"
def prepare_cut():
    out = header(["Version", "The power goes", "First cut of a machine: lost", "Later cuts: lost"], False); when = dict(later="8 s after `prepare`", now="at once", again="at once, after a second `prepare`")
    def lost(rs):
        n = sum(r["result"].startswith("lost") for r in rs); none = sum(not r["result"].startswith("lost") and r["result"] != "whole" for r in rs); silent = sum(r["silent"] == "once" for r in rs)
        return f"{n} of {len(rs)}" + f", {none} without an answer" * (none > 0) + f", {silent} silent at first" * (silent > 0) if rs else ""
    rs = sorted(rows("prepare-cut.csv"), key=lambda r: (who(r) != "old", list(when).index(r["kind"])))
    for (v, k), rs in grouped(rs, lambda r: (who(r), r["kind"])): out.append(f"| {v} | {when[k]} | {lost([r for r in rs if r['n'] == '1'])} | {lost([r for r in rs if r['n'] != '1'])} |")
    return "\n".join(out)
def dead():
    out = header(["Version", "The disk", "Good runs", "The pods stood still for (s)", "The disk was away for (s)", "Connections that Go ended after 150 s", "Other connections lost"], False); what = dict(dead="stops answering at", slow="answers every 90 s, at")
    for (v, w, s), rs in grouped(sorted(rows("dead.csv"), key=lambda r: who(r) != "old"), lambda r: (who(r), r["what"], r["step"])):
        def many(k): n, runs = sum(len(r[k].split()) for r in rs), sum(bool(r[k]) for r in rs); return f"{n} in {runs} run{'s' * (runs > 1)}" if n else "0"
        out.append(f"| {v} | {f'{what[w]} `{s}`' if w else 'never began'} | {len(good(rs))} of {len(rs)} | {span(rs, 'stood_s')} | {span(rs, 'dead_s')} | {many('gave_up')} | {many('lost')} |")
    return "\n".join(out)
def fill(old):
    new, n = re.subn(r"(?s)(<!-- (table|k3s|k3s_earlier|k3s_repaired|short|rule|bad|cuts|cuts_earlier|cuts_repaired|prepare_cut|dead) -->\n).*?(<!-- end -->)", lambda m: m[1] + globals()[m[2]]() + "\n" + m[3], old)
    if n == 0: sys.exit("the document has no table mark")
    return new
if __name__ == "__main__":
    with open(sys.argv[1]) as h: old = h.read()
    new = fill(old)
    if "check" in sys.argv[2:]: sys.exit("a table is out of date, run lab/table.py" if new != old else 0)
    with open(sys.argv[1], "w") as h: h.write(new)
