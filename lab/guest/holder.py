# Stand-in for a pod: holds N MiB of random memory, answers one line per request on a TCP port.
# "crc" recomputes the checksum of the memory, so a wrong byte after the swap shows up.
# "hi" is answered without counting, so a second client does not disturb the first.
# A web request (GET) is answered with a stream that never ends: one numbered line every 0.2 s. There only the server speaks.
# The token is random and lives only in memory: a restarted process cannot know it.
# With "more" it does three things that Postgres does too. It keeps 1 MiB in System V shared memory and a deleted file of 2 MiB open:
# "crc" reads both. And it shares a System V semaphore with the pod's second container: it goes up by one before each answer to "hi sem".
# usage: holder.py <port> <MiB> [private|shared] [more]
import ctypes, itertools, mmap, os, signal, socketserver, struct, sys, tempfile, time, zlib
# The first process of a container does not end at SIGTERM by itself. A normal reboot then waits 45 s for it, and looked twice as slow as it is.
signal.signal(signal.SIGTERM, lambda *_: os._exit(0))
port, mb = int(sys.argv[1]), int(sys.argv[2]); kind = sys.argv[3] if len(sys.argv) > 3 else "private"
B = mmap.mmap(-1, max(mb, 1) << 20, flags=(mmap.MAP_SHARED if kind == "shared" else mmap.MAP_PRIVATE) | mmap.MAP_ANONYMOUS)
for i in range(mb): B[i << 20:(i + 1) << 20] = os.urandom(1 << 20)
gone = segment = up = None
if sys.argv[4:] == ["more"]:
    C = ctypes.CDLL(None, use_errno=True); C.shmat.restype = ctypes.c_void_p; C.shmat.argtypes = [ctypes.c_int, ctypes.c_void_p, ctypes.c_int]
    new = 0o1666; i, sem = C.shmget(port, 1 << 20, new), C.semget(port, 1, new); assert min(i, sem) >= 0, os.strerror(ctypes.get_errno())    # the key is the port
    segment = (ctypes.c_char * (1 << 20)).from_address(C.shmat(i, None, 0)); segment[:] = os.urandom(1 << 20)
    gone, name = tempfile.mkstemp(); os.write(gone, os.urandom(2 << 20)); os.unlink(name)
    up = lambda: C.semop(sem, struct.pack("Hhh", 0, 1, 0), 1)
def crc():
    c = zlib.crc32(os.pread(gone, 3 << 20, 0) + segment[:]) if gone else 0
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
            if l == b"hi sem\n": assert up() == 0, "the semaphore is gone"
            self.wfile.write(f"{n} {os.getpid()} {token} {os.uname().release} {len(os.sched_getaffinity(0))} {ok}\n".encode()); self.wfile.flush()
class S(socketserver.ThreadingTCPServer): allow_reuse_address = True; daemon_threads = True
s = S(("0.0.0.0", port), H); print("ready", flush=True); s.serve_forever()
