# Breaks the judges of the k3s runs (k3s/judge.py, k3s/commits.py, k3s/cutjudge.py) and what cuts the power (k3s/watch.py) one place at a time. Every broken copy must make a test fail.
# Prints the ones that slip through. Same idea as mutate_phases.py.
import os, shutil, subprocess, sys, tempfile
from concurrent.futures import ThreadPoolExecutor
H = os.path.join(os.path.dirname(os.path.abspath(__file__)), "k3s")
J = [('if way not in ("swap", "killed", "reboot", "kexec")', "if False"), ("sorted(kind(p[\"name\"]) for p in b[\"pods\"]) != sorted(WANT) or ", ""), (' or not all(p["ready"] for p in b["pods"])', ""),
     ('elif a["boot"] == b["boot"]', "elif False"), ('if a["boot"] != b["boot"]', "if False"), ('        why += left_behind(d["left"])\n', ""), ('if way in ("swap", "kexec") and a["kernel"] == b["kernel"]', 'if a["kernel"] == b["kernel"]'), ('if way in ("swap", "kexec") and a["kernel"] != m["to"]', 'if a["kernel"] != m["to"]'), ('if way in ("swap", "kexec") and a["kernel"] == b["kernel"]', "if False"),
     ('keeps = way in ("swap", "killed")', 'keeps = way == "swap"'), ('(("left",) if way == "killed" else ())', '("left",)'), ('(("left",) if way == "killed" else ())', '()'), ('if way == "swap" and m["verify"]', 'if m["verify"]'), *((f'"{k}", ', "") for k in ("images", "hold", "criu_tables", "paused", "failed_units")), (', "plan") if', ") if"), ('f["cpus"] != m["cpus"]', "False"), ('f["cpus"] != m["cpus"]', 'len(f["cpus"]) != len(m["cpus"])'), ('a["kernel"] != m["to"]', "False"), ('("before", b), ("after", a)', '("before", b),'), ('("before", b), ("after", a)', '("after", a),'),
     ('f["dns"] != "10.43.0.1" or ', ""), (' or f["web"] != "404"', ""), ('if not f["rules"]', "if False"), ('len(f["output"]) != sum(len(p["containers"]) for p in f["pods"]) or ', ""), (' or not all(o.endswith(" pipe pipe") for o in f["output"])', ""), ('all(o.endswith(" pipe pipe")', 'all(o.endswith(" pipe")'), ('a["log"] != [1, a["log"][1], a["log"][1]] or ', ""), (' or a["log"][1] < b["log"][1] + 60', ""), ('b["log"][1] + 60', 'b["log"][1] + 59'), ('[1, a["log"][1], a["log"][1]]', '[a["log"][0], a["log"][1], a["log"][1]]'), ('[1, a["log"][1], a["log"][1]]', '[1, a["log"][1], a["log"][2]]'), ('a["rules"] != b["rules"]', "False"), ('a["rules"] != b["rules"]', 'len(a["rules"]) != len(b["rules"])'), ('m["verify"].get("result") != "ok"', "False"), ("gap[0][1] > LONGEST", "False"), ("gap[0][1] > LONGEST", "gap[0][1] >= LONGEST"),
     ('h["good"] > 50', 'h["good"] > 3'), ('c["seconds"] - 5', 'c["seconds"] - 29'), ("s[0] < m[\"ready\"]", "s[0] <= m[\"ready\"]"), ("s[0] < m[\"ready\"]", "s[0] < m[\"trigger\"] + 10"),
     ('"ns", "name"', '"name"'), ('"name", "uid"', '"name"'), ('"uid", "ip"', '"uid"'), ('"ip", "ready"', '"ip"'), ('"ready", "containers"', '"ready"'),
     ("if same != len(WANT) or", "if"), (' or len(a["pods"]) != len(WANT)', ""), ('elif sorted(kind(p["name"]) for p in a["pods"]) != sorted(WANT) or', "elif"), (' or not all(p["ready"] for p in a["pods"])', ""),
     ('if not keeps and same', "if False"), ('not h["error"] and ', ""), ('not h["holes"] and ', ""), ('h["ids"] == 1 and ', ""), ('h["good"] > 50 and ', ""), (' and h["last_at"] > c["seconds"] - 5', ""),
     ("s[0] + s[1] > t and ", ""), (' and s[0] < m["ready"] - c["start"]', ""), ("if not gap:", "if False:"), ("if other:", "if False:"), ("len(gap[:1])", "len(gap)"),
     ('crc != ["crc-ok", "crc-ok"]', 'crc == []'), ('crc in (None, [], ["crc-ok"])', 'crc in (None, [])'), ('if keeps and crc', 'if crc'), ("len(held) != len(HELD)", "not held"), ("len(held) != len(HELD)", "len(held) < len(APPS)"), ('if keeps and len(held)', "if len(held)"),
     ("if s[0] > t]", "]"), ("if not ch or", "if"), (" or not ch[-1][1]", ""), (" or ch[0][1]", ""), ("ch[-1][0] - ch[0][0]", "ch[-1][0]"), ('if c["new"][x].get("failed_from") == "start": ', ""), ("max(waits) if", "min(waits) if"), ("max(outs)", "min(outs)"), ('m["ready"] - m["trigger"]', 'm["ready"]'),
     ('"; ".join(why) or "ok"', '"ok"'), ('sys.exit(row["result"] != "ok")', "sys.exit(0)")]
C = [("confirmed < 20", "False"), ("rows[:confirmed] != list(range(1, confirmed + 1))", "False"), ("rows != list(range(1, len(rows) + 1))", "False"), ("len(rows) > confirmed + 1", "False"), ("len(rows) > confirmed + 1", "len(rows) > confirmed"), ("confirmed < 20", "confirmed < 200")]
K = [('if m.get("stays"):', 'if False:'), ('if m.get("stays"):', 'if not l["id"]:'), ('if not l["id"] or a["kernel"]', 'if a["kernel"]'), (' or a["kernel"] == b["kernel"]: why', ': why'),
     ('if not m.get("cut")', "if False"), ('a["boot"] == b["boot"]', "False"), ('a["cpus"] != b["cpus"]', "False"), ("sorted(kind(p[\"name\"]) for p in b[\"pods\"]) != sorted(WANT) or ", ""), (' or not all(p["ready"] for p in b["pods"])', ""),
     ("sorted(kind(p[\"name\"]) for p in a[\"pods\"]) != sorted(WANT) or ", ""), (' or not all(p["ready"] for p in a["pods"])', ""), ("if ids(b) & ids(a)", "if ids(b) == ids(a)"), ('if l["id"]', "if False"),
     ("    why += left_behind(l)\n", ""), ('db["result"] != "ok"', "False"), ('"; ".join(why) or "ok"', '"ok"'), ('m["ready"] - m["start"]', 'm["ready"]'), ('sys.exit(row["result"] != "ok")', "sys.exit(0)")]
W = [("f.seek(0, 2)", "0"), ("endswith(text)", "count(text)"), ("*lines, rest = rest.split", "*lines, rest = (rest + chr(10)).split"), ("time.sleep(float(delay))", "0"), ("signal.SIGKILL", "signal.SIGTERM"), ("time.sleep(float(delay))", "time.sleep(9)"), ("if not wait(", "if wait(")]
def run(x):
    name, test, m = x; s = open(f"{H}/{name}.py").read(); assert s.count(m[0]) >= 1, m
    with tempfile.TemporaryDirectory() as d:
        for f in (f"{test}.py", "clients.py", "judge.py", "watch.py", "cutjudge.py"): shutil.copy(f"{H}/{f}", d)
        with open(f"{d}/{name}.py", "w") as h: h.write(s.replace(m[0], m[1], 1))
        return name, m, subprocess.run([sys.executable, "-I", f"{d}/{test}.py"], capture_output=True).returncode
work = [("judge", "test_judge", m) for m in J] + [("commits", "test_commits", m) for m in C] + [("cutjudge", "test_cut", m) for m in K] + [("watch", "test_cut", m) for m in W]
with ThreadPoolExecutor(3) as p: left = [(n, m) for n, m, rc in p.map(run, work) if rc == 0]
print(len(work), "mutants,", len(left), "survived"); [print("SURVIVED", *x) for x in left]; sys.exit(bool(left))
