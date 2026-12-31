# Turns one raw run folder into one row. All times come from the Mac's clock (serial stamps and the client).
# A run is "ok" only if the same connection answered again, from the same pid, on a different kernel,
# with a good memory checksum and all CPUs online. Anything else is recorded as FAIL with the reason.
import csv, os, re, sys
O, name, arch, cpus, mb, mode, kind, out = sys.argv[1:9]
rd = lambda f: open(os.path.join(O, f), errors="replace").read() if os.path.exists(os.path.join(O, f)) else ""
marks = {}
for l in rd("serial.txt").splitlines():
    m = re.match(r"([\d.]+) .*?@@ (\S+)(.*)", l)
    if m: marks.setdefault(m[2], (float(m[1]), m[3].strip()))
c = rd("client.txt"); t = lambda k: marks[k][0] if k in marks else None
d = lambda a, b: round(b - a, 2) if a is not None and b is not None else ""
gaps = [tuple(map(float, g)) for g in re.findall(r"\(([\d.]+), ([\d.]+), ([\d.]+)\)", c)]
gap = max(gaps, key=lambda g: g[2]) if gaps else (None, None, "")
f = re.search(r"first: \d+ pid (\d+) kernel (\S+)", c); z = re.search(r"last: \d+ pid (\d+) kernel (\S+) cpus (\d+) (\S+)", c)
bad = []
if "error: None" not in c: bad.append("client " + (re.search(r"error: (.*)", c) or [0, "none"])[1])
if not (f and z): bad.append("no replies")
else:
    if f[1] != z[1]: bad.append("pid changed")
    if f[2] == z[2]: bad.append("kernel did not change")
    if z[4] != "crc-ok": bad.append("checksum " + z[4])
    if z[3] != cpus: bad.append(f"{z[3]} of {cpus} cpus")
bad += [k + " " + marks[k][1] for k in ("ABORT", "RESTORE-FAIL") if k in marks]
up = re.search(r"uptime ([\d.]+)", marks.get("back-start", (0, ""))[1]); ks = t("back-start") - float(up[1]) if up else None
sz = re.search(r"img_kb (\d+)", marks.get("sync-end", (0, ""))[1])
row = dict(run=name, arch=arch, cpus=cpus, pod_mib=mb, mode=mode, memory=kind, result="ok" if not bad else "FAIL: " + "; ".join(bad),
  pause_s=gap[2], save_s=d(t("freeze-start"), t("dump-end")), sync_s=d(t("dump-end"), t("sync-end")), jump_s=d(t("sync-end"), ks), boot_s=d(ks, t("back-start")),
  net_wait_s=d(t("back-start"), t("net-up")), restore_s=d(t("net-up"), t("restore-ok")), reconnect_s=d(t("released"), gap[1]), image_mib=int(sz[1]) // 1024 if sz else "",
  host_load=(re.search(r"load averages?: ([\d.]+)", rd("host.txt")) or [0, ""])[1], kernels=f"{f[2].split('-')[0]}>{z[2].split('-')[0]}" if f and z else "")
new = not os.path.exists(out)
with open(out, "a", newline="") as h:
    w = csv.DictWriter(h, row.keys()); new and w.writeheader(); w.writerow(row)
print(" ".join(f"{k}={v}" for k, v in row.items()))
