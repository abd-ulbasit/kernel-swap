# Runs on the Mac: one TCP connection held through the swap, one request every 50 ms.
# Prints every gap over 0.5 s with Mac clock times, then asks for the memory checksum.
# usage: client.py <port> <seconds after the gap to keep going> <max seconds> [ip]
import socket, sys, time
port, after, dur = int(sys.argv[1]), float(sys.argv[2]), float(sys.argv[3]); ip = sys.argv[4] if len(sys.argv) > 4 else "127.0.0.1"
s = socket.create_connection((ip, port)); s.setsockopt(6, 1, 1); s.settimeout(dur); f = s.makefile("rb")
T = time.time(); n = 0; first = last = None; gaps = []; stop = T + dur; err = None
try:
    while time.time() < stop:
        a = time.time(); s.sendall(b"x" * 63 + b"\n"); r = f.readline(); b = time.time()
        if not r: raise EOFError("connection closed")
        n += 1; last = r.decode().strip(); first = first or last
        if b - a > .5:
            gaps.append((round(a, 3), round(b, 3), round(b - a, 2)))
            if b - a > 3: stop = min(stop, b + after)
        time.sleep(.05)
    s.sendall(b"crc\n"); last = f.readline().decode().strip()
except Exception as e: err = repr(e)
print("replies", n, "| first:", first, "| last:", last, "| gaps (from, to, seconds):", gaps, "| error:", err)
