# In the guest: what does kernel-swap wait for before the jump? Looks every 20 ms which of its threads is in fsync or sync, for which file, and where in the kernel it stands.
# One line for each wait, with its length, and once a second what the disk does. It only reads /proc and /sys, and writes to its output, which another computer keeps.
# usage: sealwait.py   ends with the kernel, or after 10 minutes
import collections, os, sys, time
CALLS = {"74": "fsync", "75": "fdatasync", "162": "sync", "306": "syncfs"}       # x86_64
def read(path):
    try:
        with open(path) as h: return h.read()
    except OSError: return ""
def pids(name): return [p for p in os.listdir("/proc") if p.isdigit() and read(f"/proc/{p}/comm").strip() == name]
def where(task): return " < ".join(l.split()[-1].split("+")[0] for l in read(f"{task}/stack").splitlines()[:7])
def disk(): f = read("/sys/block/vda/stat").split(); return [int(x) for x in f] if f else [0] * 17
def now(): return float(read("/proc/uptime").split()[0])
def say(*x): print(*x, flush=True)
waits = {}; old, second, seen = disk(), 0, []
say("probe", os.uname().release, "up", now())
end = time.time() + 600
while time.time() < end:
    t = now(); alive = set()
    if t - second >= 1:
        d = disk(); m = dict(l.split(":") for l in read("/proc/meminfo").splitlines()); g = [a - b for a, b in zip(d, old)]; old = d
        # fields of /sys/block/*/stat: 0 reads, 2 sectors read, 4 writes, 6 sectors written, 7 ms writing, 8 in flight, 11 discards, 13 sectors discarded, 15 flushes, 16 ms flushing
        say(f"{t:.1f} disk: writes {g[4]} MB {g[6] >> 11} ms {g[7]}, reads {g[0]} MB {g[2] >> 11}, flushes {g[15]} ms {g[16]}, discards {g[11]} MB {g[13] >> 11}, in flight {d[8]}; dirty MB {int(m['Dirty'].split()[0]) >> 10} writeback MB {int(m['Writeback'].split()[0]) >> 10} free MB {int(m['MemFree'].split()[0]) >> 10}")
        for p in pids("btrfs-transaction")[:1]: say(f"{t:.1f} btrfs-transaction: {where('/proc/' + p)}")
        second = t; seen = pids("kernel-swap")
    for p in seen:
        try: tasks = os.listdir(f"/proc/{p}/task")
        except OSError: continue
        for q in tasks:
            task = f"/proc/{p}/task/{q}"; s = read(f"{task}/syscall").split()
            if not s or s[0] not in CALLS: continue
            try: path = os.readlink(f"/proc/{p}/fd/{int(s[1], 16)}") if s[0] != "162" else ""
            except OSError: path = "?"
            key = (q, CALLS[s[0]], path); alive.add(key)
            w = waits.setdefault(key, [t, collections.Counter()]); w[1][where(task)] += 1
    for key in [k for k in waits if k not in alive]:
        began, places = waits.pop(key); say(f"{began:.2f} {key[1]} {key[2]} took {t - began:.2f} s:", "; ".join(f"{n}x {p}" for p, n in places.most_common(3)))
    time.sleep(.02)
