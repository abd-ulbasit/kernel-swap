# Breaks phases.py one place at a time. Every broken copy must make a test fail. Prints the ones that slip through.
import os, shutil, subprocess, sys, tempfile
from concurrent.futures import ThreadPoolExecutor
H = os.path.dirname(os.path.abspath(__file__)); S = open(H + "/phases.py").read()
M = [("error: None\" not in c", "error: None\" in c"), ("f[1] != z[1]", "False"), ("f[2] == z[2]", "False"), ('z[4] != "crc-ok"', "False"), ("z[3] != cpus", "False"),
     ("if not (f and z)", "if False and not (f and z)"), ('("ABORT", "RESTORE-FAIL")', '("ABORT",)'), ('("ABORT", "RESTORE-FAIL")', '("RESTORE-FAIL",)'), ("key=lambda g: g[2]", "key=lambda g: -g[2]"),
     ('d(t("freeze-start"), t("dump-end"))', 'd(t("freeze-start"), t("sync-end"))'), ('d(t("sync-end"), ks)', 'd(t("dump-end"), ks)'), ('d(ks, t("back-start"))', 'd(ks, t("net-up"))'),
     ('d(t("net-up"), t("restore-ok"))', 'd(t("back-start"), t("restore-ok"))'), ('d(t("released"), gap[1])', 'd(t("restore-ok"), gap[1])'), ("- float(up[1])", ""), ("// 1024", ""), ("round(b - a, 2)", "round(a - b, 2)")]
def run(m):
    assert S.count(m[0]) >= 1, m
    with tempfile.TemporaryDirectory() as d:
        shutil.copy(H + "/test_phases.py", d); open(d + "/phases.py", "w").write(S.replace(m[0], m[1], 1))
        return m, subprocess.run([sys.executable, "-I", d + "/test_phases.py"], capture_output=True).returncode
with ThreadPoolExecutor(3) as p: left = [m for m, rc in p.map(run, M) if rc == 0]
print(len(M), "mutants,", len(left), "survived"); [print("SURVIVED", m) for m in left]; sys.exit(bool(left))
