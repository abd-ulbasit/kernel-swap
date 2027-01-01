# Five clients outside the machine. Each keeps ONE connection open and asks for a number that must grow by exactly one per answer,
# plus an identity that a restarted program cannot repeat. The fifth, push, only listens: a stream from the memory pod through port 80, so through the load balancer pod of k3s
# and Traefik. Nobody but the server speaks there, so nothing the client sends can repair a translation that was lost on the way. A second set opens a new connection every 0.2 s, to time the outage a restart causes.
# usage: clients.py <host> <stop file> <max seconds>   prints one JSON object. The outside clock is used: the machine's own clock jumps.
import base64, hashlib, hmac, json, os, re, socket, struct, sys, threading, time
WEB = os.environ.get("WEB", "192.168.127.3:80")                       # the node's second address, see node.sh
PORTS = dict(memory=31300, podinfo=31198, valkey=31379, postgres=31432); T0 = time.time(); now = lambda: round(time.time() - T0, 3)
PATIENCE = float(os.environ.get("PATIENCE", 150))        # s without an answer, then a held connection counts as lost. See dead.sh for the reason to change it
def connect(host, port, wait):
    s = socket.create_connection((host, port), timeout=min(wait / 2, 10))       # so a new connection of hello() gets 1 s, then the next one tries
    s.settimeout(wait); s.setsockopt(6, 1, 1); return s, s.makefile("rb")
def need(b):
    if not b: raise EOFError("connection closed")
    return b
def http(host, wait=PATIENCE):
    s, f = connect(host, PORTS["podinfo"], wait)
    def ask():
        s.sendall(b"GET /metrics HTTP/1.1\r\nHost: x\r\n\r\n"); need(f.readline()); size, chunked = 0, False
        while (h := need(f.readline()).lower()) != b"\r\n":
            if h.startswith(b"content-length"): size = int(h.split(b":")[1])
            if h.startswith(b"transfer-encoding") and b"chunked" in h: chunked = True
        if chunked:
            body = b""
            while n := int(need(f.readline()), 16): body += f.read(n); f.readline()
            f.readline()
        else: body = f.read(size)
        return int(float(re.search(rb'promhttp_metric_handler_requests_total\{code="200"\} (\S+)', body)[1])), "-"
    return ask
def valkey(host, wait=PATIENCE):
    s, f = connect(host, PORTS["valkey"], wait)
    def ask():
        s.sendall(b"INCR lab\r\nINFO server\r\n"); n = int(need(f.readline())[1:]); info = f.read(int(need(f.readline())[1:]) + 2)
        return n, re.search(rb"run_id:(\w+)", info)[1].decode()
    return ask
def postgres(host, wait=PATIENCE, bare=False):
    s, f = connect(host, PORTS["postgres"], wait)
    def msg(): t = need(f.read(1)); return t, f.read(struct.unpack(">i", f.read(4))[0] - 4)
    def send(t, d): s.sendall(t + struct.pack(">i", len(d) + 4) + d)
    b = b"user\0postgres\0database\0postgres\0\0"; s.sendall(struct.pack(">ii", len(b) + 8, 196608) + b)
    H = lambda k, m: hmac.new(k, m, "sha256").digest(); nonce = base64.b64encode(os.urandom(12)).decode(); hello1 = "n=,r=" + nonce
    while True:                                                    # SCRAM login with the test password x
        t, d = msg()
        if t == b"E": raise RuntimeError(d.decode(errors="replace"))
        if t == b"Z": break
        if t == b"R" and d[:4] == b"\0\0\0\x0a": m = ("n,," + hello1).encode(); send(b"p", b"SCRAM-SHA-256\0" + struct.pack(">i", len(m)) + m)
        if t == b"R" and d[:4] == b"\0\0\0\x0b":
            sf = d[4:].decode(); a = dict(x.split("=", 1) for x in sf.split(",")); key = H(hashlib.pbkdf2_hmac("sha256", b"x", base64.b64decode(a["s"]), int(a["i"])), b"Client Key")
            wo = "c=biws,r=" + a["r"]; sig = H(hashlib.sha256(key).digest(), f"{hello1},{sf},{wo}".encode()); send(b"p", (wo + ",p=" + base64.b64encode(bytes(x ^ y for x, y in zip(key, sig))).decode()).encode())
    def q(sql):
        send(b"Q", sql.encode() + b"\0"); out = []
        while True:
            t, d = msg()
            if t == b"D": out.append(d[6:6 + struct.unpack(">i", d[2:6])[0]].decode())
            if t == b"E": raise RuntimeError(d.decode(errors="replace"))
            if t == b"Z": return out
    if bare: return q
    q("begin"); q("create temp table lab(i int)")                  # an open transaction: it exists only in this one server process
    def ask(): q("insert into lab values (1)"); n, i = q("select count(*)||' '||pg_backend_pid()||'@'||pg_postmaster_start_time()::text from lab")[0].split(" ", 1); return int(n), i
    return ask
def memory(host, wait=PATIENCE):
    s, f = connect(host, PORTS["memory"], wait)
    def line(m): s.sendall(m); return need(f.readline()).decode().split()
    def ask(): r = line(b"x\n"); return int(r[0]), r[1] + "@" + r[2]
    ask.check = lambda: line(b"crc\n")[5]                         # reads all of the pod's memory and compares its checksum
    return ask
def push(_, wait=PATIENCE):
    host, port = WEB.split(":"); s, f = connect(host, int(port), wait); s.sendall(b"GET /push HTTP/1.1\r\nHost: x\r\n\r\n"); status = need(f.readline())
    if b" 200 " not in status: raise RuntimeError(status.decode(errors="replace").strip())
    while need(f.readline()) != b"\r\n": pass
    def lines():
        rest = b""                                                  # a proxy may cut the stream into other pieces than the server did
        while n := int(need(f.readline()), 16): *whole, rest = (rest + need(f.read(n))).split(b"\n"); f.readline(); yield from whole
    stream = lines()
    def ask(): n, pid, token = need(next(stream, b"")).decode().split(); return int(n), f"{pid}@{token}"
    return ask
def hello(host, app):
    "One new connection, one answer. It must not move the counters that the held connections watch."
    if app == "postgres": return postgres(host, 2)()                # its table belongs to this one connection
    s, f = connect(host, PORTS[app], 2)
    # An open connection alone proves nothing: a relay on the way accepts it while the machine is down.
    ask = dict(memory=b"hi\n", podinfo=b"GET /healthz HTTP/1.0\r\n\r\n", valkey=b"PING\r\n")[app]
    with s: s.sendall(ask); assert need(f.readline()).split()[-1] in (b"OK", b"+PONG", b"-")
LAST = 60    # seconds for the last answers. A busy computer needs over 5 s to read 500 MiB once more
APPS = dict(memory=memory, podinfo=http, valkey=valkey, postgres=postgres); HELD = dict(APPS, push=push)
def hold(host, app, stop, out):
    o = out[app] = dict(good=0, first=None, last=None, id=None, ids=0, holes=0, slow=[], error=""); before = None
    try:
        ask = HELD[app](host); check = getattr(ask, "check", None); o["at"] = now()
        if check: o["crc"] = [check()]
        while not stop():
            a = time.time(); n, i = ask(); d = time.time() - a
            if before is not None and n != before + 1: o["holes"] += 1
            if i != o["id"]: o["id"] = i; o["ids"] += 1
            if d > 1: o["slow"].append([round(a - T0, 3), round(d, 3)])
            before = o["last"] = n; o["first"] = n if o["first"] is None else o["first"]; o["good"] += 1; o["last_at"] = now(); time.sleep(.05)
        if check: o["crc"].append(check())
    except Exception as e: o["error"] = f"{type(e).__name__}: {e}"[:200]; o["error_at"] = now()
def fresh(host, app, stop, out):
    """When did a new connection stop working, and when did it work again? Every change is kept.
    A failure counts from the moment that attempt began. It took up to 10 s to fail, and once only its end was noted, which made every outage too short."""
    o = out[app] = dict(changes=[], failed_from="start"); good = None
    while not stop():
        t = now()
        try: hello(host, app); g = True
        except Exception: g = False
        if g != good: o["changes"].append([now() if g else t, g]); good = g
        time.sleep(.2)
def pulse(stop, out, limit=.5):
    "When did this computer itself stand still? A slow answer at that moment says nothing about the pods."
    last = now()
    while not stop():
        time.sleep(.05); t = now()
        if t - last > limit: out.append([round(last, 3), round(t - last, 3)])
        last = t
def main(host, flag, limit):
    stop = lambda: os.path.exists(flag) or time.time() - T0 > limit; held, new, stalls = {}, {}, []; threading.Thread(target=pulse, args=(stop, stalls), daemon=True).start()
    ts = [threading.Thread(target=f, args=(host, a, stop, o), daemon=True) for f, o, which in ((hold, held, HELD), (fresh, new, APPS)) for a in which]; [t.start() for t in ts]
    while not stop(): time.sleep(.1)
    end = now()                                                    # before the wait: one client that hangs must not make the others look old
    for t in ts: t.join(max(0, LAST - (now() - end)))
    return dict(start=round(T0, 3), seconds=end, held=held, new=new, stalls=stalls)
if __name__ == "__main__": print(json.dumps({**main(sys.argv[1], sys.argv[2], float(sys.argv[3])), "run": os.environ.get("RUN_ID")}))
