# Tell waiting clients "try again now". Run right after traffic is let through again.
# While a machine is away, a client's TCP doubles its retry time, so it may sit silent for as long again after the machine is back.
# RFC 6069: an ICMP "host unreachable" that quotes the client's own unanswered packet makes it take one doubling back. Linux does
# this (tcp_ld_RTO_revert), and sends at once if the shorter time is already over. So a handful of these ends the wait.
# The quoted packet needs the number the client is waiting on. CRIU saved it: inq_seq in tcp-stream-*.img.
# usage: nudge.py <image folder> <local port>
import glob, re, socket, struct, subprocess, sys, time
def fields(b):
    "Numbers of one protobuf message, by field. Enough for tcp_stream_entry, which has only plain numbers in front."
    def varint(i):
        v = s = 0
        while True:
            v |= (b[i] & 127) << s; s += 7; i += 1
            if b[i - 1] < 128: return v, i
    i, o = 0, {}
    while i < len(b):
        k, i = varint(i); kind = k & 7
        if kind == 0: o[k >> 3], i = varint(i)
        elif kind == 5: o[k >> 3] = struct.unpack_from("<I", b, i)[0]; i += 4
        elif kind == 1: i += 8
        elif kind == 2: n, i = varint(i); i += n
        else: raise ValueError(f"unknown protobuf kind {kind}")
    return o
def inq_seq(path):
    with open(path, "rb") as h: d = h.read()
    size = struct.unpack_from("<I", d, 8)[0]                       # two magic numbers, then the length of the first entry
    return fields(d[12:12 + size])[2]
def checksum(b):
    s = sum(struct.unpack(f"!{len(b) // 2}H", b)); s = (s >> 16) + (s & 0xffff); return ~(s + (s >> 16)) & 0xffff
def icmp(client, cport, server, sport, seq):
    ip = struct.pack("!BBHHHBBH4s4s", 0x45, 0, 40, 0, 0x4000, 64, 6, 0, socket.inet_aton(client), socket.inet_aton(server))
    ip = ip[:10] + struct.pack("!H", checksum(ip)) + ip[12:]
    body = struct.pack("!BBHI", 3, 1, 0, 0) + ip + struct.pack("!HHI", cport, sport, seq & 0xffffffff)
    return body[:2] + struct.pack("!H", checksum(body)) + body[4:]
if __name__ == "__main__":
    folder, port = sys.argv[1], int(sys.argv[2]); seqs = [inq_seq(p) for p in glob.glob(folder + "/tcp-stream-*.img")]
    peers = re.findall(r"(\d+\.\d+\.\d+\.\d+):%d\s+(\d+\.\d+\.\d+\.\d+):(\d+)" % port, subprocess.run(["ss", "-tnH", "state", "established", f"sport = :{port}"], capture_output=True, text=True).stdout)
    r = socket.socket(socket.AF_INET, socket.SOCK_RAW, socket.IPPROTO_ICMP)
    for _ in range(12):                                            # 12 doublings of 0.2 s are 13 minutes, more than any swap
        for server, client, cport in peers:
            for q in seqs: r.sendto(icmp(client, int(cport), server, port, q), (client, 0))   # a wrong number is ignored by the client
        time.sleep(.01)
    print("nudged", len(peers), "clients")
