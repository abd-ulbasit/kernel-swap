# Which cases the x86 workflow runs. Prints the chosen groups as a GitHub Actions matrix.
# An unknown name fails. The workflow used to add groups nobody asked for: "include" beside a list adds what it cannot match.
# usage: groups.py '["cpus", "big"]'   (the word all: every group)
import json, sys
def cases(mode, *sizes): return " ".join(f"{c}:{mb}:{mode}:private" for c, mb in sizes)
def four(*mb): return [(4, m) for m in mb]
FAST = 1_000_000_000   # bytes per second of the fixed-speed disk, the speed named in stop rule 2
GROUPS = dict(
    cpus=dict(mem=3072, cases=cases("disk", (1, 250), (2, 250), (4, 250))), small=dict(mem=4096, cases=cases("disk", *four(500, 1000))),
    middle=dict(mem=8192, cases=cases("disk", *four(2000, 4000))), big=dict(mem=13312, cases=cases("disk", (4, 8192))),
    lazy=dict(mem=13312, cases=cases("lazy", *four(1000, 4000, 8192))),
    **{f"fast-{m}": dict(mem=7168, fast=FAST, cases=cases(m, *four(250, 500, 1000, 5000))) for m in ("disk", "direct", "lazy", "lazydirect", "prelazy")})
def choose(text):
    names = list(GROUPS) if text.strip() == "all" else json.loads(text)
    if not isinstance(names, list) or not names or len(set(map(str, names))) != len(names): raise SystemExit(f"want a JSON list of different names, got {text!r}")
    bad = [n for n in names if n not in GROUPS]
    if bad: raise SystemExit(f"unknown groups {bad}, known: {list(GROUPS)}")
    return {"include": [dict(group=n, fast="", **{k: v for k, v in GROUPS[n].items() if k != "fast"}) | {k: str(v) for k, v in GROUPS[n].items() if k == "fast"} for n in names]}
if __name__ == "__main__": print(json.dumps(choose(sys.argv[1])))
