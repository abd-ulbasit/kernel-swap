# The program of the odd pods (odd.yaml). Each keeps one unusual thing that a swap could lose, and says once a second whether it is still there:
# "<number> <kernel> ok" or "<number> <kernel> CHANGED <what>". What was wrong once stays wrong. A program that started again begins at 1 and cannot know the old contents.
# usage: odd.py memory | pinned | owner | taker | semaphore | settings <file>... | nothing | once | talk [host]
import ctypes, fcntl, itertools, os, signal, socket, struct, sys, tempfile, threading, time, zlib
signal.signal(signal.SIGTERM, lambda *_: os._exit(0))            # see holder.py
say = lambda *words: os.write(1, (" ".join(map(str, words)) + "\n").encode())        # one piece, so that two threads cannot mix their lines
def memory():
    "a deleted file of 16 MiB that is still open, a file of 9 MiB with an extended attribute on a volume in memory, and bytes that wait in a pair of sockets"
    f, name = tempfile.mkstemp(); os.write(f, os.urandom(16 << 20)); os.unlink(name); m = open("/mem/big", "wb+"); m.write(os.urandom(9 << 20)); m.flush(); os.setxattr("/mem/big", "user.odd", b"kept")
    a, b = socket.socketpair(); a.send(b"waiting"); m.seek(0)
    return lambda: (a.fileno(), zlib.crc32(os.pread(f, 17 << 20, 0)), zlib.crc32(os.pread(m.fileno(), 10 << 20, 0)), b.recv(9, socket.MSG_PEEK), os.getxattr("/mem/big", "user.odd"))
def pinned():
    "three threads: one may run on CPU 1 only, one on CPUs 0 and 2, and the third on all"
    ids = [threading.get_native_id()]; ready = threading.Barrier(3)
    def other(): ids.append(threading.get_native_id()); ready.wait(); time.sleep(1e9)
    for _ in range(2): threading.Thread(target=other, daemon=True).start()
    ready.wait(); os.sched_setaffinity(ids[0], {1}); os.sched_setaffinity(ids[1], {0, 2}); return lambda: [sorted(os.sched_getaffinity(i)) for i in ids]
def owner():
    "holds the lock of a file that another container of the pod would take at once. With it goes 64 MiB of memory, so that this one comes back later than the other"
    f = open("/shared/lock", "w"); fcntl.flock(f, fcntl.LOCK_EX); m = os.urandom(64 << 20); return lambda: (f.fileno(), zlib.crc32(m))
def taker():
    "asks for that lock all the time, and may never get it. It could if it ran for a moment without the other. Whether it does is luck, so it also says when it ran first on a new kernel"
    while not os.path.exists("/shared/lock"): time.sleep(.1)
    time.sleep(2); f = open("/shared/lock"); got = []
    def ask():
        kernel = os.uname().release
        while not got:
            if os.uname().release != kernel: kernel = os.uname().release; say("first ran at %.2f" % time.clock_gettime(time.CLOCK_BOOTTIME))        # the same clock as in talk
            try: fcntl.flock(f, fcntl.LOCK_EX | fcntl.LOCK_NB); got.append(time.clock_gettime(time.CLOCK_BOOTTIME))
            except BlockingIOError: time.sleep(.001)
    threading.Thread(target=ask, daemon=True).start(); return lambda: list(got)
def semaphore():
    "a System V semaphore at 3 and a message that waits in a queue, in a pod without shared memory. The other containers of the pod use neither"
    C = ctypes.CDLL(None, use_errno=True); s, q = C.semget(7301, 1, 0o1666), C.msgget(7301, 0o1666); assert min(s, q) >= 0, os.strerror(ctypes.get_errno())
    move = lambda by: C.semop(s, struct.pack("Hhh", 0, by, 0o4000), 1); text = struct.pack("l", 1) + os.urandom(8); assert move(3) == 0 and C.msgsnd(q, text, 8, 0) == 0
    def look():
        b = ctypes.create_string_buffer(len(text)); taken = [move(-3), move(-1), move(3)]        # 3 can be taken, and not one more
        got = C.msgrcv(q, b, 8, 0, 0o4000); C.msgsnd(q, b.raw, 8, 0); return taken, got, b.raw
    return look
def settings(): return lambda: [open(f).read().split() for f in sys.argv[2:]]
def nothing(): return lambda: 0
def talk():
    """two pods with one connection. Both ends send a number ten times a second, so after a swap both wait for an answer while the traffic is blocked.
    Each says when it hears the other. From the moment when the tool opened the traffic there must be no long silence"""
    if sys.argv[2:]:                                     # an address that kube-proxy does not know yet swallows the first try without a word, so give up early and come again
        s = socket.create_connection((sys.argv[2], 7400), 5); s.settimeout(None)
    else: l = socket.create_server(("", 7400)); s = l.accept()[0]
    def send():
        for i in itertools.count(1): s.sendall(b"%d\n" % i); time.sleep(.1)
    def hear():
        kernel = os.uname().release; left = 0
        for want, line in enumerate(s.makefile("rb"), 1):
            if int(line) != want: break
            if os.uname().release != kernel: kernel = os.uname().release; left = 150       # the first ones may have waited here since before the swap
            if left: left -= 1; say("heard the other at %.2f" % time.clock_gettime(time.CLOCK_BOOTTIME))        # for a restored program this goes on from the old kernel. See odd.sh
        lost.append(1)
    lost = []; [threading.Thread(target=f, daemon=True).start() for f in (send, hear)]; return lambda: len(lost)
def once():
    "a program like that of a Job: it ends as soon as it sees the new kernel"
    first = os.uname().release
    while os.uname().release == first: time.sleep(.05)
    say("done on", os.uname().release); sys.exit()
mode = sys.argv[1]; look = dict(memory=memory, pinned=pinned, owner=owner, taker=taker, semaphore=semaphore, settings=settings, nothing=nothing, once=once, talk=talk)[mode](); first = look(); wrong = ""; n = 0
while True:
    for _ in range(100 if mode == "semaphore" else 1):           # a busy program notices when something comes back late, and not only when it is gone
        now = look(); wrong = wrong or now != first and f"CHANGED {first} became {now}"; time.sleep(.01 if mode == "semaphore" else 1)
    n += 1; say(n, os.uname().release, wrong or "ok")
