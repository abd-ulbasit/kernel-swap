# Sends one command to QEMU's control socket and prints the answer. usage: mon.py <socket> <command>
import socket, sys
s = socket.socket(socket.AF_UNIX); s.settimeout(60); s.connect(sys.argv[1]); b = b""
def upto():
    global b
    while not b.rstrip().endswith(b"(qemu)"):
        d = s.recv(65536)
        if not d: break
        b += d
    r, b = b, b""; return r.decode(errors="replace").replace("\r", "")
upto(); s.sendall(sys.argv[2].encode() + b"\n"); print(upto().rsplit("(qemu)", 1)[0].strip())
