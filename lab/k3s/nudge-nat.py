# The nudge of lab/guest/nudge.py for clients that come in through a NodePort: they know the node's address and port, not the pod's.
# Both are in the connection tracking table. Our message must pass untouched, so it is marked and not tracked.
# usage: nudge-nat.py <image folder>... [--tracked: leave tracking on, to see what it breaks]
import glob, os, re, socket, subprocess, sys, time
sys.path.insert(0, "/root")
from nudge import icmp, inq_seq
MARK = 0x6B73; plain = "--tracked" in sys.argv; seqs = sorted({inq_seq(p) for d in sys.argv[1:] if d[0] != "-" for p in glob.glob(d + "/tcp-stream-*.img")})
def run(*a, **k): return subprocess.run(a, capture_output=True, text=True, **k).stdout
own = set(re.findall(r"inet (\S+?)/", run("ip", "-4", "addr"))); clients = []
for l in run("conntrack", "-L", "-p", "tcp", "--state", "ESTABLISHED").splitlines():
    a = re.findall(r"(src|dst|sport|dport)=(\S+)", l)
    if len(a) == 8 and a[1][1] in own and a[0][1] not in own: clients.append((a[0][1], int(a[2][1]), a[1][1], int(a[3][1])))
if not plain: subprocess.run(["nft", "-f", "-"], input=f"table inet nudge {{ chain o {{ type filter hook output priority -300; meta mark {MARK} notrack; }}; }}", text=True, check=True)
r = socket.socket(socket.AF_INET, socket.SOCK_RAW, socket.IPPROTO_ICMP); r.setsockopt(socket.SOL_SOCKET, 36, MARK)
for _ in range(12):
    for c, cp, n, np in clients:
        for q in seqs: r.sendto(icmp(c, cp, n, np, q), (c, 0))
    time.sleep(.01)
if not plain: subprocess.run(["nft", "delete", "table", "inet", "nudge"], check=True)
print("nudged", len(clients), "clients with", len(seqs), "numbers")
