# Breaks phases.py one place at a time. Every broken copy must make a test fail. Prints the ones that slip through.
import os, shutil, subprocess, sys, tempfile
from concurrent.futures import ThreadPoolExecutor
H = os.path.dirname(os.path.abspath(__file__)); S = open(H + "/phases.py").read()
M = [('abs(gap[0] - t("freeze-start")) < 2', "True"), ('abs(gap[0] - t("freeze-start"))', '(gap[0] - t("freeze-start"))'), ('abs(gap[0] - t("freeze-start"))', '(t("freeze-start") - gap[0])'), ('-.5 < gap[1]', '-99 < gap[1]'), (' < LATE)', ')'), ('LATE = 90', 'LATE = 89'), ('came[1] != z["kernel"]', 'False'),
     ('if c.get("error")', "if False"), ('for k in ("pid", "token")', 'for k in ("token",)'), ('for k in ("pid", "token")', 'for k in ("pid",)'), ('a["kernel"] == z["kernel"]', "False"), ('a["crc"] != "crc-ok" or ', ""), (' or z["crc"] != "crc-ok"', ""),
     ('z["cpus"] != cpus', "False"), ('!= c["count"] - 1', '< c["count"] - 1'), ('!= c["count"] - 1', '> c["count"] - 1'), ("if late:", "if False:"), ("if gap is None", "if False"), ("!= 1: bad.append(f\"step", "< 1: bad.append(f\"step"), ("!= 1: bad.append(f\"step", "> 1: bad.append(f\"step"),
     ('("ABORT", "RESTORE-FAIL")', '("ABORT",)'), ('("ABORT", "RESTORE-FAIL")', '("RESTORE-FAIL",)'), ('mode != "luo" and', ""), ("int(mb) <= img <=", "img <="), ("<= int(mb) * 1.05 + 60", ""), ("key=lambda g: g[1] - g[0]", "key=lambda g: g[0] - g[1]"), ('if not c: bad.append', 'if False: bad.append'),
     ('d(t("freeze-start"), t("dump-end"))', 'd(t("freeze-start"), t("sync-end"))'), ('d(t("sync-end"), ks)', 'd(t("dump-end"), ks)'), ('d(ks, t("back-start"))', 'd(ks, t("net-up"))'), ('d(t("back-start"), t("net-up"))', 'd(ks, t("net-up"))'),
     ('d(t("net-up"), t("restore-ok"))', 'd(t("back-start"), t("restore-ok"))'), ('d(t("released"), gap[1])', 'd(t("restore-ok"), gap[1])'), ("- float(up[1])", ""), ("// 1024", ""), ("round(b - a, 2)", "round(a - b, 2)"),
     ('d(t("freeze-start"), t("released"))', 'd(t("freeze-start"), t("restore-ok"))'), ('d(t("freeze-start"), t("released"))', 'd(t("dump-end"), t("released"))'),
     ('if old != ",".join(row)', 'if False'), ('note("nudged")', 'note("released")'), ('r"^qemu .* net', 'r"^qemu .* accel'), ('("probe", "loaded"', '("loaded"'), ('("disk_write_mbs", "write_mbs")', '("disk_write_mbs", "read_mbs")'), ('("disk_read_mbs", "read_mbs")', '("disk_read_mbs", "write_mbs")'), ('("hash_mbs", "hash_mbs")', '("hash_mbs", "read_mbs")')]
def run(m):
    assert S.count(m[0]) >= 1, m
    with tempfile.TemporaryDirectory() as d:
        shutil.copy(H + "/test_phases.py", d); open(d + "/phases.py", "w").write(S.replace(m[0], m[1], 1))
        return m, subprocess.run([sys.executable, "-I", d + "/test_phases.py"], capture_output=True).returncode
with ThreadPoolExecutor(3) as p: left = [m for m, rc in p.map(run, M) if rc == 0]
print(len(M), "mutants,", len(left), "survived"); [print("SURVIVED", m) for m in left]; sys.exit(bool(left))
