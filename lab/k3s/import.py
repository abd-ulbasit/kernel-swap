# Takes the results of a GitHub run into this repository: rows into results/*.csv, raw files beside them, each run under the next free number.
# Every row comes along, also a bad one. A run that is here already is refused, so nothing is counted twice.
# usage: import.py <commit of the tool> <folder of one artifact>...   |   import.py check: does today's judge still say the same about every run?
# The commit goes into the column "version": lab/table.py keeps the runs of one version apart from those of earlier ones.
import csv, json, os, re, shutil, sys
H = os.path.dirname(os.path.abspath(__file__)); sys.path.insert(0, H)
import cutjudge, judge
R = os.path.join(H, "..", "..", "results"); KINDS = {"k3s.csv": "raw-k3s", "cuts.csv": "raw-cuts", "plain.csv": "raw-plain"}
def rows(path):
    if not os.path.exists(path): return []
    with open(path, newline="") as h: return list(csv.DictReader(h))
def same(a, b):
    "the same run: every file in both folders is equal"
    names = sorted(os.listdir(a)); read = lambda d, n: open(os.path.join(d, n), "rb").read()
    return names == sorted(os.listdir(b)) and all(read(a, n) == read(b, n) for n in names)
def take(folder, version, results=R):
    "returns the new names; fails before the first copy if anything is missing or here already"
    todo = []
    for table, raw in KINDS.items():
        for r in rows(os.path.join(folder, table)):
            src = os.path.join(folder, raw, r["run"]); stem = re.sub(r"-\d+$", "", r["run"])
            if not os.path.isdir(src): raise SystemExit(f"{src}: a row without raw files")
            old = os.path.join(results, raw); here = [d for d in os.listdir(old) if d.startswith(stem + "-")] if os.path.isdir(old) else []
            if any(same(src, os.path.join(old, d)) for d in here): raise SystemExit(f"{src} is here already")
            todo.append((table, raw, r, src, stem))
    if not todo: raise SystemExit(f"{folder}: no rows")
    for _, _, r, _, _ in todo:
        if r["run"].startswith("-"): raise SystemExit(f"{r['run']}: no processor in the name, so the machine did not answer. Name it first, or its row counts nowhere")
    for raw in set(KINDS.values()):                # a run that was cut off has files and no row. It would vanish without a word
        for d in sorted(os.listdir(os.path.join(folder, raw))) if os.path.isdir(os.path.join(folder, raw)) else []:
            if not any(t[1] == raw and t[2]["run"] == d for t in todo): raise SystemExit(f"{folder}/{raw}/{d}: raw files without a row. Give it one that says why")
    out = []
    for table, raw, r, src, stem in todo:
        n = 1
        while os.path.exists(os.path.join(results, raw, f"{stem}-{n}")): n += 1
        name = f"{stem}-{n}"; shutil.copytree(src, os.path.join(results, raw, name)); path = os.path.join(results, table); new = not os.path.exists(path)
        with open(path, "a", newline="") as h:
            w = csv.DictWriter(h, [*r, "version"], lineterminator="\n"); new and w.writeheader(); w.writerow({**r, "run": name, "version": version})
        out.append(name)
    return out
def rest(folder):
    "texts that belong to no table: pods that are refused, and what the swap used. They are copied by hand, so they are named here"
    return sorted(f"{raw}/{n}" for raw in os.listdir(folder) if raw.startswith("raw-") and raw not in KINDS.values() for n in os.listdir(os.path.join(folder, raw)))
def check(results=R):
    "today's judge on every stored run. Runs from before the judge looked at the pods' output have no such facts, and are counted apart"
    bad, seen, old = [], 0, 0
    for r in rows(os.path.join(results, "k3s.csv")):
        d = os.path.join(results, "raw-k3s", r["run"])
        try:
            with open(os.path.join(d, "before.json")) as h: new = "output" in json.load(h)
        except (OSError, ValueError, TypeError): new = True      # the judge will say what is wrong with it
        if not new: old += 1; continue
        seen += 1; now = {k: str(v) for k, v in judge.judge(d, r["way"]).items()}
        if now != {k: r[k] for k in now}: bad.append(f"{r['run']}: {now}")
    for r in rows(os.path.join(results, "cuts.csv")):
        seen += 1; now = {k: str(v) for k, v in cutjudge.judge(os.path.join(results, "raw-cuts", r["run"]), r["step"]).items()}
        if now != {k: r[k] for k in now}: bad.append(f"{r['run']}: {now}")
    print(f"{seen} runs judged again, {old} older ones left out, {len(bad)} differ"); [print(b) for b in bad]; return bad
if __name__ == "__main__":
    if sys.argv[1:] == ["check"]: sys.exit(bool(check()))
    if not re.fullmatch("[0-9a-f]{7}", "".join(sys.argv[1:2])) or not sys.argv[2:]: sys.exit("usage: import.py <commit, 7 letters> <folder>...")
    for folder in sys.argv[2:]: print(*take(folder, sys.argv[1]), *(f"{n}: has no row, copy it by hand" for n in rest(folder)), sep="\n")
