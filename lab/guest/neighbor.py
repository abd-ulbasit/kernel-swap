# The second container of the memory pod. It holds two connections to the first one over the pod's own loopback: on one it asks all the
# time, on the other the first one speaks all the time. So whichever container comes back first after a swap says something at once,
# and must not be told "nobody listens here" because the other one is still on its way.
# When a connection breaks, stays silent for a minute (or PATIENCE seconds), or another process answers, this ends. Kubernetes counts that as a restart,
# and so the judge sees it.
# With "more" the first one also lifts a System V semaphore before each answer, and this one takes it down again. If each had a copy of its
# own after a swap, there would be nothing to take. It is not attached to the other's shared memory: CRIU cannot do that for two containers.
# It also prints one numbered line a second. In the pod's log none may be missing.
# usage: neighbor.py <port> [more]
import ctypes, os, signal, socket, struct, sys, threading, time
signal.signal(signal.SIGTERM, lambda *_: os._exit(0))            # see holder.py
def connect():
    while True:                                      # the first container fills its memory before it listens
        try: s = socket.create_connection(("127.0.0.1", int(sys.argv[1])), timeout=float(os.environ.get("PATIENCE", 60))); return s, s.makefile("rb")
        except OSError: time.sleep(.5)
def taker():
    C = ctypes.CDLL(None, use_errno=True); i = C.semget(int(sys.argv[1]), 1, 0); assert i >= 0, os.strerror(ctypes.get_errno())
    return lambda: C.semop(i, struct.pack("Hhh", 0, -1, 0o4000), 1) == 0                # 0o4000: do not wait
def ask():
    s, f = connect(); first = None; take = taker() if sys.argv[2:] == ["more"] else None
    while True:
        s.sendall(b"hi sem\n" if take else b"hi\n"); answer = f.readline().split(); first = first or answer[2]
        assert answer[2] == first, "another process answers"
        assert not take or take(), "the semaphore is not shared"
        time.sleep(.02)
def listen():
    s, f = connect(); s.sendall(b"GET /push HTTP/1.1\r\n\r\n"); want = 1
    while f.readline() != b"\r\n": pass              # the headers
    while f.readline().strip():                      # the size of the next piece
        n = int(f.readline().split()[0]); f.readline(); assert n == want, f"line {n} instead of {want}"; want += 1
    raise EOFError("the stream ended")
def count():
    n = 0
    while True: n += 1; print(f"line {n}", flush=True); time.sleep(1)
def end(what):
    try: what()
    except Exception as e: print(f"{what.__name__}: {type(e).__name__} {e}", file=sys.stderr, flush=True); os._exit(1)
for f in (listen, count): threading.Thread(target=end, args=(f,), daemon=True).start()
end(ask)
