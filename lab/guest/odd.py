# The program of the odd pods (odd.yaml). Each keeps one unusual thing that a swap could lose, and says once a second whether it is still there:
# "<number> <kernel> ok" or "<number> <kernel> CHANGED <what>". What was wrong once stays wrong. A program that started again begins at 1 and cannot know the old contents.
# usage: odd.py memory | semaphore | settings <file>... | nothing | once
import ctypes, os, signal, socket, struct, sys, tempfile, time, zlib
signal.signal(signal.SIGTERM, lambda *_: os._exit(0))            # see holder.py
def memory():
    "a deleted file of 16 MiB that is still open, a file of 9 MiB on a volume in memory, and bytes that wait in a pair of sockets"
    f, name = tempfile.mkstemp(); os.write(f, os.urandom(16 << 20)); os.unlink(name); m = open("/mem/big", "wb+"); m.write(os.urandom(9 << 20)); m.flush()
    a, b = socket.socketpair(); a.send(b"waiting"); m.seek(0)
    return lambda: (a.fileno(), zlib.crc32(os.pread(f, 17 << 20, 0)), zlib.crc32(os.pread(m.fileno(), 10 << 20, 0)), b.recv(9, socket.MSG_PEEK))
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
def once():
    "a program like that of a Job: it ends as soon as it sees the new kernel"
    first = os.uname().release
    while os.uname().release == first: time.sleep(.05)
    print("done on", os.uname().release, flush=True); sys.exit()
mode = sys.argv[1]; look = dict(memory=memory, semaphore=semaphore, settings=settings, nothing=nothing, once=once)[mode](); first = look(); wrong = ""; n = 0
while True:
    for _ in range(100 if mode == "semaphore" else 1):           # a busy program notices when something comes back late, and not only when it is gone
        now = look(); wrong = wrong or now != first and f"CHANGED {first} became {now}"; time.sleep(.01 if mode == "semaphore" else 1)
    n += 1; print(n, os.uname().release, wrong or "ok", flush=True)
