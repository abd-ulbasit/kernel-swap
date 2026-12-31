# Stand-in for a pod: holds N MiB of random memory, answers one line per request on a TCP port.
# "crc" recomputes the checksum of the memory, so a wrong byte after the swap shows up.
# "hi" is answered without counting, so a second client does not disturb the first.
# A web request (GET) is answered with a stream that never ends: one numbered line every 0.2 s. There only the server speaks.
# The token is random and lives only in memory: a restarted process cannot know it.
# usage: holder.py <port> <MiB> [private|shared]
import itertools, mmap, os, socketserver, sys, time, zlib
port, mb = int(sys.argv[1]), int(sys.argv[2]); kind = sys.argv[3] if len(sys.argv) > 3 else "private"
B = mmap.mmap(-1, max(mb, 1) << 20, flags=(mmap.MAP_SHARED if kind == "shared" else mmap.MAP_PRIVATE) | mmap.MAP_ANONYMOUS)
for i in range(mb): B[i << 20:(i + 1) << 20] = os.urandom(1 << 20)
def crc():
    c = 0
    for i in range(mb): c = zlib.crc32(B[i << 20:(i + 1) << 20], c)
    return c
want = crc(); n = 0; token = os.urandom(8).hex()
class H(socketserver.StreamRequestHandler):
    def push(self):
        while self.rfile.readline().strip(): pass    # the headers
        self.wfile.write(b"HTTP/1.1 200 OK\r\nContent-Type: text/event-stream\r\nTransfer-Encoding: chunked\r\n\r\n")
        try:
            for i in itertools.count(1): b = f"{i} {os.getpid()} {token}\n".encode(); self.wfile.write(b"%x\r\n%s\r\n" % (len(b), b)); time.sleep(.2)
        except OSError: pass                          # the client went away
    def handle(self):
        global n
        while (l := self.rfile.readline()):
            if l.startswith(b"GET "): return self.push()
            n += not l.startswith(b"hi"); ok = ("crc-ok" if crc() == want else "CRC-BAD") if l.startswith(b"crc") else "-"
            self.wfile.write(f"{n} {os.getpid()} {token} {os.uname().release} {len(os.sched_getaffinity(0))} {ok}\n".encode()); self.wfile.flush()
class S(socketserver.ThreadingTCPServer): allow_reuse_address = True; daemon_threads = True
s = S(("0.0.0.0", port), H); print("ready", flush=True); s.serve_forever()
