# Breaks the two judges of the k3s runs (k3s/judge.py, k3s/commits.py) one place at a time. Every broken copy must make a test fail.
# Prints the ones that slip through. Same idea as mutate_phases.py.
import os, shutil, subprocess, sys, tempfile
from concurrent.futures import ThreadPoolExecutor
H = os.path.join(os.path.dirname(os.path.abspath(__file__)), "k3s")
J = [('if way not in ("swap", "reboot", "kexec")', "if False"), ("sorted(kind(p[\"name\"]) for p in b[\"pods\"]) != sorted(WANT) or ", ""), (' or not all(p["ready"] for p in b["pods"])', ""),
     ('a["boot"] == b["boot"]', "False"), ('way != "reboot" and a["kernel"]', 'a["kernel"]'), ('way != "reboot" and a["kernel"] == b["kernel"]', "False"), ('a["cpus"] != b["cpus"]', "False"), ('a["cpus"] != b["cpus"]', 'a["cpus"] > b["cpus"]'),
     ('"ns", "name"', '"name"'), ('"name", "uid"', '"name"'), ('"uid", "ip"', '"uid"'), ('"ip", "ready"', '"ip"'), ('"ready", "containers"', '"ready"'),
     ("if same != len(WANT) or", "if"), (' or len(a["pods"]) != len(WANT)', ""), ('elif sorted(kind(p["name"]) for p in a["pods"]) != sorted(WANT) or', "elif"), (' or not all(p["ready"] for p in a["pods"])', ""),
     ('if way != "swap" and same', "if False"), ('not h["error"] and ', ""), ('not h["holes"] and ', ""), ('h["ids"] == 1 and ', ""), ('h["good"] > 50 and ', ""), (' and h["last_at"] > c["seconds"] - 5', ""),
     ("s[0] + s[1] > t and ", ""), (" and s[0] < t + 30", ""), ("if not gap:", "if False:"), ("if other:", "if False:"), ("len(gap[:1])", "len(gap)"),
     ('.get("crc") != ["crc-ok", "crc-ok"]', '.get("crc") == []'), ('if way == "swap" and c["held"].get', 'if c["held"].get'), ("len(held) != len(APPS)", "not held"), ('if way == "swap" and len(held)', "if len(held)"),
     ("if s[0] > t]", "]"), ("if not ch or", "if"), (" or not ch[-1][1]", ""), (" or ch[0][1]", ""), ("ch[-1][0] - ch[0][0]", "ch[-1][0]"), ("max(waits) if", "min(waits) if"), ("max(outs)", "min(outs)"), ('m["ready"] - m["trigger"]', 'm["ready"]'),
     ('"; ".join(why) or "ok"', '"ok"'), ('sys.exit(row["result"] != "ok")', "sys.exit(0)")]
C = [("confirmed < 20", "False"), ("rows[:confirmed] != list(range(1, confirmed + 1))", "False"), ("rows != list(range(1, len(rows) + 1))", "False"), ("len(rows) > confirmed + 1", "False"), ("len(rows) > confirmed + 1", "len(rows) > confirmed"), ("confirmed < 20", "confirmed < 200")]
def run(x):
    name, test, m = x; s = open(f"{H}/{name}.py").read(); assert s.count(m[0]) >= 1, m
    with tempfile.TemporaryDirectory() as d:
        for f in (f"{test}.py", "clients.py", "judge.py"): shutil.copy(f"{H}/{f}", d)
        with open(f"{d}/{name}.py", "w") as h: h.write(s.replace(m[0], m[1], 1))
        return name, m, subprocess.run([sys.executable, "-I", f"{d}/{test}.py"], capture_output=True).returncode
work = [("judge", "test_judge", m) for m in J] + [("commits", "test_commits", m) for m in C]
with ThreadPoolExecutor(3) as p: left = [(n, m) for n, m, rc in p.map(run, work) if rc == 0]
print(len(work), "mutants,", len(left), "survived"); [print("SURVIVED", *x) for x in left]; sys.exit(bool(left))
