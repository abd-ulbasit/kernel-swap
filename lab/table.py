# Writes the results table into a document, between "<!-- table -->" and "<!-- end -->", from the CSV files. So no number is typed by hand.
# usage: table.py <document> [check]   check: fail if the document is not up to date
import collections, csv, os, re, statistics, sys
R = os.path.join(os.path.dirname(os.path.abspath(__file__)), "..", "results")
WAYS = dict(disk="written, read back at once", lazy="read back on demand", direct="past the page cache", lazydirect="past the page cache, on demand", prelazy="copied ahead, then only changes")
def span(rows, col): v = sorted(float(r[col]) for r in rows if r[col] != ""); return "" if not v else f"{v[0]:.1f}" if f"{v[0]:.1f}" == f"{v[-1]:.1f}" else f"{v[0]:.1f} to {v[-1]:.1f}"
def table():
    out = ["| Processor | CPUs | Pod memory | Images | Good runs | Away (s) | Client waited (s) | Save (s) | Restore (s) | Raw |", "|---|---|---|---|---|---|---|---|---|---|"]
    for name, raw, disk in (("runs.csv", "raw", "own disk"), ("runs-1gb.csv", "raw-1gb", "disk held at 1 GB/s")):
        g = collections.OrderedDict()
        with open(f"{R}/{name}") as h: rows = list(csv.DictReader(h))
        for r in sorted(rows, key=lambda r: (r["arch"], list(WAYS).index(r["mode"]), int(r["cpus"]), int(r["pod_mib"]))): g.setdefault((r["arch"], r["cpus"], r["pod_mib"], r["mode"], r["memory"]), []).append(r)
        for (arch, cpus, mb, mode, mem), rs in g.items():
            ok = [r for r in rs if r["result"] == "ok"]
            out.append(f"| {arch} | {cpus} | {int(mb):,} MiB | {disk}, {WAYS[mode]} | {len(ok)} of {len(rs)} | {span(ok, 'down_s')} | {span(ok, 'pause_s')} | {span(ok, 'save_s')} | {span(ok, 'restore_s')} | [{raw}](../results/{raw}) |")
    return "\n".join(out)
if __name__ == "__main__":
    with open(sys.argv[1]) as h: old = h.read()
    new, n = re.subn(r"(?s)(<!-- table -->\n).*?(\n<!-- end -->)", lambda m: m[1] + table() + m[2], old)
    if n != 1: sys.exit("the document needs exactly one table mark")
    if "check" in sys.argv[2:]: sys.exit("the table is out of date, run lab/table.py" if new != old else 0)
    with open(sys.argv[1], "w") as h: h.write(new)
