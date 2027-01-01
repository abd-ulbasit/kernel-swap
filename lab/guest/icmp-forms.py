"""Send "host unreachable" to both ends of every connection of a pod, once quoting the packet as the pod wrote it and once
as a router on the way sees it. Show which one k3s's network rules drop and which one reaches the pod.
The result is in results/raw/odd-pods/icmp-forms.txt. Run it on the node. It harms nothing: no end waits at that moment."""
import re, socket, struct, subprocess, glob, os
os.environ["PATH"] += ":/var/lib/rancher/k3s/data/current/bin/aux:/var/lib/rancher/k3s/data/current/bin"
sh = lambda c: subprocess.run(c, shell=True, capture_output=True, text=True).stdout
def csum(b):
    s = sum(struct.unpack("!%dH" % (len(b)//2), b)); s = (s >> 16) + (s & 0xffff); return ~(s + (s >> 16)) & 0xffff
def pkt(f, fp, t, tp, seq):
    ip = bytearray(struct.pack("!BBHHHBBH4s4s", 0x45, 0, 40, 0, 0x4000, 64, 6, 0, socket.inet_aton(f), socket.inet_aton(t))); ip[10:12] = struct.pack("!H", csum(bytes(ip)))
    b = bytearray(struct.pack("!BBHI", 3, 1, 0, 0) + bytes(ip) + struct.pack("!HHI", fp, tp, seq)); b[2:4] = struct.pack("!H", csum(bytes(b))); return bytes(b)
def counters():
    drop = sum(int(m) for m in re.findall(r"^\[(\d+):\d+\] -A KUBE-NWPLCY-COMMON .*INVALID -j DROP", sh("iptables-save -c"), re.M))
    got = {}
    for n in glob.glob("/run/netns/*"):
        a = re.search(r"inet (10\.42\S+)/", sh(f"nsenter --net={n} ip -4 addr show eth0")); v = re.search(r"IcmpInDestUnreachs\s+(\d+)", sh(f"nsenter --net={n} nstat -asz IcmpInDestUnreachs"))
        if a and v: got[a[1]] = int(v[1])
    return drop, got
s = socket.socket(socket.AF_INET, socket.SOCK_RAW, socket.IPPROTO_ICMP)
T = r"src=(\S+) dst=(\S+) sport=(\d+) dport=(\d+) "
for line in sh("conntrack -L -p tcp --state ESTABLISHED 2>/dev/null").splitlines():
    if not re.search("src=10[.]42", line): continue
    print(line); o, r = [(a, b, int(c), int(d)) for a, b, c, d in re.findall(T, line)]
    for name, me, other in (("the one who began", o, r), ("the one who answers", r, o)):
        if not me[0].startswith("10.42."): continue
        for form, dst, p in (("as the pod wrote it ", me[0], (me[0], me[2], me[1], me[3])), ("as a router sees it  ", other[1], (other[1], other[3], other[0], other[2]))):
            d0, g0 = counters()
            try: s.sendto(pkt(*p, 1), (dst, 0)); res = "sent"
            except OSError as e: res = e.strerror
            d1, g1 = counters()
            print(f"  {name}, {form}: {res}; dropped as INVALID +{d1-d0}; arrived in pod {[(k, v-g0.get(k,0)) for k, v in g1.items() if v != g0.get(k,0)]}")
