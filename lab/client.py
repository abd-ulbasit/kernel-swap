# Runs on the Mac: one TCP connection held through the swap, one request every 50 ms. Prints one JSON object.
# The whole memory is read and checked before and after, and both reads are timed, so slow memory shows up too.
# usage: client.py <port> <seconds to go on after the long gap> <max seconds> [ip]
import json, socket, sys, time
port, after, dur = int(sys.argv[1]), float(sys.argv[2]), float(sys.argv[3]); ip = sys.argv[4] if len(sys.argv) > 4 else "127.0.0.1"
o = dict(replies=[], gaps=[], error=None); keep = lambda r: dict(zip(("n", "pid", "token", "kernel", "cpus", "crc"), r.decode().split()))
try:
    s = socket.create_connection((ip, port)); s.setsockopt(6, 1, 1); s.settimeout(dur); f = s.makefile("rb")
    def ask(m):
        a = time.time(); s.sendall(m + b"\n"); r = f.readline()
        if not r: raise EOFError("connection closed")
        o["count"] = o.get("count", 0) + 1; return a, time.time(), keep(r)
    a, b, o["first"] = ask(b"crc"); o["full_read_before_s"] = round(b - a, 3); print("connected", file=sys.stderr, flush=True)
    T = time.time(); stop = T + dur; seen = False
    while time.time() < stop:
        a, b, r = ask(b"x" * 63)
        if b - a > .5:
            o["gaps"].append((round(a, 3), round(b, 3)))
            if r["kernel"] != o["first"]["kernel"] and not seen: seen = True; stop = min(stop, b + after)
        time.sleep(.05)
    a, b, o["last"] = ask(b"crc"); o["full_read_after_s"] = round(b - a, 3)
except Exception as e: o["error"] = repr(e)
del o["replies"]; print(json.dumps(o))
