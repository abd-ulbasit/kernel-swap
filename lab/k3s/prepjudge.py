#!/usr/bin/env python3
# Says for each power cut after `prepare` whether all that it wrote is still there. prepcut.sh writes the text that this reads.
# What belongs to the tool is not listed here but found: it is what a machine has more after prepare and a full sync than before it ever had the tool.
# If this were wrong, the repair would look good without being it. So the measure itself is checked too: all files of FILES, two links and two units have to be in it.
# usage: prepjudge.py <csv to write> <text of a machine>...
import csv, os, re, sys
U = "/etc/systemd/system"; FILES = ["/etc/criu/runc.conf", f"{U}/k3s.service.d/kernel-swap.conf", f"{U}/kernel-swap-boot.service", f"{U}/kernel-swap-hold.service", "/usr/local/libexec/kernel-swap/keep-asleep", "/usr/local/libexec/kernel-swap/kernel-swap"]
LAB = "/usr/local/bin/kernel-swap"; FIELDS = ["version", "n", "kind", "result", "first", "prepare_ms", "after_ms", "silent", "lab"]
TIMES = {"now": (0, 1000), "again": (0, 1000), "later": (8000, 9000)}
def path(line): w = line.split(); return w[1] if len(w[0]) == 64 else w[2] if w[0] in "fdl" else ""      # "<sum>  <path>", or "<type> <mode> <path> <where a link leads>"
def is_lab(line): return path(line) == LAB
def split(text):
    """The machine's first line, and for each cut its parts: start, cut, after, and after the first cut also whole."""
    head, cuts, part = None, [], None
    for line in text.splitlines():
        if line.startswith("== machine "): head = line.split()[2:]
        elif m := re.fullmatch(r"== (\d+) (now|later|again)", line): cuts.append(dict(n=int(m[1]), kind=m[2], parts={})); part = None
        elif line.startswith("-- ") and cuts: part = cuts[-1]["parts"].setdefault(line[3:], [])
        elif part is not None: part.append(line)
    if not head or len(head) != 2 or not cuts: raise ValueError("this is not the text of a machine")
    return head, cuts
def more(part): return {l[2:] for l in part if l.startswith("> ")}
def gone(part): return {l[2:] for l in part if l.startswith("< ") and not l.startswith("< unit ")}
def boot(part): return next((l for l in part if l.startswith("boot ")), None)
def measure(cuts, program):
    whole = cuts[0]["parts"].get("whole", []); tool = {l for l in more(whole) if not is_lab(l)}
    files = {l.split()[1]: l.split()[0] for l in tool if len(l.split()[0]) == 64}
    there = [p for p in FILES if p in files and any(l.startswith("f ") and path(l) == p for l in tool)]; links = [l for l in tool if l.startswith("l ")]; units = [l for l in tool if l.startswith("unit ") and l.endswith(" enabled")]
    if there != FILES or len(links) != 2 or len(units) != 2: raise ValueError(f"after prepare and sync there are {len(there)} files, {len(links)} links and {len(units)} units, so nothing can be said")
    if files[FILES[-1]] != program: raise ValueError("another program was installed than the one that was built")
    return tool
def result(c, tool):
    p = c["parts"]; words = "\n".join(p.get("cut", []))
    for part in ("start", "cut", "after"):
        if part not in p: raise ValueError(f"cut {c['n']} has no part '{part}'")
    took, cut, first = re.search(r"(?m)^PREPARED in (\d+) ms$", words), re.search(r"(?m)^cut (\d+) ms after the word$", words), re.search(r"(?m)^first prepare ended with (\d+)$", words)
    row = dict(first=first[1] if first else "", prepare_ms=int(took[1]) if took else None, after_ms=int(cut[1]) if cut else None, silent="once" if "silent once" in p["cut"] else "", lab="")
    def say(): # the first thing that is wrong
        if not boot(p["start"]): return "no look before the cut"
        if more(p["start"]) or gone(p["start"]): return "not clean before: " + " ".join(sorted(more(p["start"]) | gone(p["start"]))[0].split()[:3])
        if not took: return "prepare failed"
        if not cut: return "never cut"
        low, high = TIMES[c["kind"]]
        if not low <= int(cut[1]) <= high: return f"cut at the wrong time: {cut[1]} ms"
        if c["kind"] == "again" and not first: return "no first prepare"
        if "SILENT" in p["after"]: return "silent"
        if not boot(p["after"]): return "no look after the cut"
        if boot(p["after"]) == boot(p["start"]): return "same boot"
        row["lab"] = "whole" if len([l for l in more(p["after"]) if is_lab(l)]) == 2 else "lost"
        lost = sorted(tool - more(p["after"])) + sorted(gone(p["after"]))
        return f"lost {len(lost)} of {len(tool)}: {' '.join(lost[0].split()[:3])}" if lost else "whole"
    return dict(row, result=say())
def judge(text):
    (version, program), cuts = split(text); alone = len(cuts) == 1 and "SILENT" in cuts[0]["parts"].get("after", [])      # silent at the first cut: there never was a measure
    tool = set() if alone else measure(cuts, program)
    return [dict(version=version, n=c["n"], kind=c["kind"], **result(c, tool)) for c in cuts]
def sums(rows):
    out = {}
    for r in rows:
        s = out.setdefault((r["version"], "first cut" if int(r["n"]) == 1 else "later cuts", r["kind"]), [0, 0, 0]); s[0] += 1; s[1] += r["result"].startswith("lost"); s[2] += r["result"] != "whole" and not r["result"].startswith("lost")
    return [(*k, *v) for k, v in sorted(out.items())]
if __name__ == "__main__":
    rows = []
    for name in sys.argv[2:]:
        with open(name) as h: rows += [dict(machine=os.path.splitext(os.path.basename(name))[0], **r) for r in judge(h.read())]
    with open(sys.argv[1], "w", newline="") as h: w = csv.DictWriter(h, ["machine"] + FIELDS, lineterminator="\n"); w.writeheader(); w.writerows(rows)
    for version, which, kind, n, lost, other in sums(rows): print(f"{version}, {which}, {kind}: lost {lost} of {n}" + (f", {other} without an answer" if other else ""))
