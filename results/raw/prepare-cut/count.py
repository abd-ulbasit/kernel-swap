# Counts the cuts of the probes from the texts in this folder. usage: count.py
# Lost: after the boot the units of the tool are gone. The fifth probe asked less exactly: the units are not enabled, or the lab's copy of the program is gone. Silent: QEMU had started, and the machine did not answer.
import glob, os, re
here = os.path.dirname(os.path.abspath(__file__)); lost = {}; cuts = {}
for name in sorted(glob.glob(here + "/*probe*.txt")):
    short = os.path.basename(name).split("-")[0]; text = open(name).read()
    for part in re.split(r"(?m)^(?=(?:run \d+, )?try \d+, )", text)[1:]:
        n = int(re.search(r"try (\d+)", part)[1]); tool = "before the cut: nothing" not in part and ", nothing," not in part
        if short == "first" and "before the cut\n" not in part: continue      # the machine was silent before already, so this cut shows nothing new
        c = cuts.setdefault((short, "tool installed again before each cut" if tool else "tool not touched"), [0, 0, 0]); c[0] += 1
        if "start ended with 1" in part or short == "second": c[2] += 1       # QEMU itself did not start, the next start worked
        elif "NOT BACK" in part: c[1] += 1
        after = part.split("the power went")[-1] if "the power went" in part else ""
        unit = re.search(r"(?m)^kernel-swap-hold: (\S+)", after); either = re.search(r"tool (lost|whole)", part)
        if unit: kind, gone = "the units were looked at", unit[1].startswith("not-found")
        elif either: kind, gone = "the units or the lab's copy of the program", either[1] == "lost"
        else: continue
        w = lost.setdefault((kind, "first cut of a machine" if n == 1 else "later cuts"), [0, 0]); w[1] += 1; w[0] += gone
for k, (a, b, c) in sorted(cuts.items()): print(f"{k[0]} probe, {k[1]}: {a} cuts, {b} silent, {c} where QEMU did not start at first")
for k, (a, b) in sorted(lost.items()): print(f"{k[0]}, {k[1]}: lost {a} of {b}")
