# Stand-in for a pod: holds N MiB of random memory, answers one line per request on a TCP port.
# "crc" recomputes the checksum of the memory, so a wrong byte after the swap shows up.
# "hi" is answered without counting, so a second client does not disturb the first.
# The token is random and lives only in memory: a restarted process cannot know it.
# usage: holder.py <port> <MiB> [private|shared]
import mmap, os, socketserver, sys, zlib
port, mb = int(sys.argv[1]), int(sys.argv[2]); kind = sys.argv[3] if len(sys.argv) > 3 else "private"
B = mmap.mmap(-1, max(mb, 1) << 20, flags=(mmap.MAP_SHARED if kind == "shared" else mmap.MAP_PRIVATE) | mmap.MAP_ANONYMOUS)
for i in range(mb): B[i << 20:(i + 1) << 20] = os.urandom(1 << 20)
def crc():
    c = 0
    for i in range(mb): c = zlib.crc32(B[i << 20:(i + 1) << 20], c)
    return c
want = crc(); n = 0; token = os.urandom(8).hex()
class H(socketserver.StreamRequestHandler):
    def handle(self):
        global n
        while (l := self.rfile.readline()):
            n += not l.startswith(b"hi"); ok = ("crc-ok" if crc() == want else "CRC-BAD") if l.startswith(b"crc") else "-"
            self.wfile.write(f"{n} {os.getpid()} {token} {os.uname().release} {len(os.sched_getaffinity(0))} {ok}\n".encode()); self.wfile.flush()
class S(socketserver.ThreadingTCPServer): allow_reuse_address = True; daemon_threads = True
s = S(("0.0.0.0", port), H); print("ready", flush=True); s.serve_forever()
