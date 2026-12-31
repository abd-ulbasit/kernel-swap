# Copies the machine's serial port to a file and stamps every line with the Mac's clock,
# because the guest clock jumps across kexec. usage: seriallog.py <socket> <outfile>
import socket, sys, time
s = socket.socket(socket.AF_UNIX)
for _ in range(100):
    try: s.connect(sys.argv[1]); break
    except OSError: time.sleep(.05)
out = open(sys.argv[2], "w", buffering=1, errors="replace"); buf = b""; t = None
while True:
    d = s.recv(65536)
    if not d: break
    now = time.time()
    for i, part in enumerate(d.split(b"\n")):
        if i: out.write(f"{t or now:.3f} {buf.decode(errors='replace').rstrip()}\n"); buf, t = b"", None
        if part and not buf: t = now
        buf += part
