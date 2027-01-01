# Turns one raw run folder into one row. All times come from the Mac's clock (serial stamps and the client).
# This is the judge for every number we publish, so it says "ok" only when nothing is missing or odd:
# same process and secret token, a counter without holes, a good checksum, another kernel, all CPUs, every step
# seen exactly once, an image of the right size, and no slow answers after the swap.
import csv, json, os, re, sys
O, name, arch, cpus, mb, mode, kind, out = sys.argv[1:9]
def rd(f):
    p = os.path.join(O, f)
    if not os.path.exists(p): return ""
    with open(p, errors="replace") as h: return h.read()
STEPS = ("probe", "loaded", "freeze-start", "dump-end", "sync-end", "kexec-now", "back-start", "net-up", "restore-ok", "released")
marks = {}
for l in rd("serial.txt").splitlines():
    m = re.match(r"([\d.]+) .*?@@ (\S+)(.*)", l)
    if m: marks.setdefault(m[2], []).append((float(m[1]), m[3].strip()))
t = lambda k: marks[k][0][0] if k in marks else None
note = lambda k: marks[k][0][1] if k in marks else ""
d = lambda a, b: round(b - a, 2) if a is not None and b is not None else ""
try: c = json.loads(rd("client.txt").strip().splitlines()[-1])
except (IndexError, ValueError): c = {}
a, z, gaps, bad = c.get("first"), c.get("last"), c.get("gaps", []), []
if not c: bad.append("no client result")
if c.get("error"): bad.append("client " + c["error"])
gap = max(gaps, key=lambda g: g[1] - g[0]) if gaps else None
if c and not (a and z): bad.append("no reply after the swap")
elif c:
    for k in ("pid", "token"):
        if a[k] != z[k]: bad.append(k + " changed")
    if a["kernel"] == z["kernel"]: bad.append("kernel did not change")
    if a["crc"] != "crc-ok" or z["crc"] != "crc-ok": bad.append(f"checksum {a['crc']} then {z['crc']}")
    if z["cpus"] != cpus: bad.append(f"{z['cpus']} of {cpus} cpus")
    if int(z["n"]) - int(a["n"]) != c["count"] - 1: bad.append(f"counter went from {a['n']} to {z['n']} in {c['count']} replies")
    late = [round(g[1] - g[0], 1) for g in gaps if g is not gap and g[1] - g[0] > 1]
    if late: bad.append(f"other slow replies {late[:5]}")
    if gap is None: bad.append("no pause seen")
for k in STEPS:
    if len(marks.get(k, [])) != 1: bad.append(f"step {k} seen {len(marks.get(k, []))} times")
bad += [k + " " + note(k) for k in marks if k in ("ABORT", "RESTORE-FAIL")]
# The files of two runs look good, each by itself. So they have to fit: the pause begins when the program is frozen, and ends at most LATE seconds after it was let go.
LATE = 90
if gap and t("freeze-start") and t("released") and not (abs(gap[0] - t("freeze-start")) < 2 and -.5 < gap[1] - t("released") < LATE): bad.append("the pause does not fit the swap")
came = re.search(r"kernel (\S+)", note("back-start"))
if z and came and came[1] != z["kernel"]: bad.append(f"came back in kernel {came[1]}, the client saw {z['kernel']}")
up = re.search(r"uptime ([\d.]+)", note("back-start")); ks = t("back-start") - float(up[1]) if up else None
sz = re.search(r"img_kb (\d+)", note("sync-end")); img = int(sz[1]) // 1024 if sz else ""
if img != "" and mode != "luo" and not int(mb) <= img <= int(mb) * 1.05 + 60: bad.append(f"image is {img} MiB")
row = dict(run=name, arch=arch, cpus=cpus, pod_mib=mb, mode=mode, memory=kind, result="ok" if not bad else "FAIL: " + "; ".join(bad),
  pause_s=d(*gap) if gap else "", down_s=d(t("freeze-start"), t("released")), save_s=d(t("freeze-start"), t("dump-end")), sync_s=d(t("dump-end"), t("sync-end")), jump_s=d(t("sync-end"), ks), boot_s=d(ks, t("back-start")),
  net_wait_s=d(t("back-start"), t("net-up")), restore_s=d(t("net-up"), t("restore-ok")), reconnect_s=d(t("released"), gap[1]) if gap else "",
  read_before_s=c.get("full_read_before_s", ""), read_after_s=c.get("full_read_after_s", ""), image_mib=img,
  **{col: (re.search(key + r" (\d+)", note("probe")) or ["", ""])[1] for col, key in (("disk_write_mbs", "write_mbs"), ("disk_read_mbs", "read_mbs"), ("hash_mbs", "hash_mbs"))},
  net=(re.search(r"^qemu .* net (\w+)", rd("host.txt"), re.M) or ["", ""])[1], nudged=(note("nudged").split() or [""])[0],
  host_load=(re.search(r"load averages?: ([\d.]+)", rd("host.txt")) or [0, ""])[1], kernels=f"{a['kernel'].split('-')[0]}>{z['kernel'].split('-')[0]}" if a and z else "")
new = not os.path.exists(out)
if not new:
    with open(out) as h: old = h.readline().strip()
    if old != ",".join(row): sys.exit(f"{out} has other columns, rebuild it with lab/rejudge.sh. This run is safe in {O}")
with open(out, "a", newline="") as h:
    w = csv.DictWriter(h, row.keys()); new and w.writeheader(); w.writerow(row)
print(" ".join(f"{k}={v}" for k, v in row.items()))
