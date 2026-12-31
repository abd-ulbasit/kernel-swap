# Asks QEMU for all registers over and over for N seconds. Each time, QEMU marks its own copy as the one to use.
import socket, sys, time
s = socket.socket(socket.AF_UNIX); s.settimeout(60); s.connect(sys.argv[1]); end = time.time() + float(sys.argv[2]); n = 0
def upto():
    b = b""
    while not b.rstrip().endswith(b"(qemu)"): b += s.recv(1 << 20)
upto()
while time.time() < end: s.sendall(b"info registers -a\n"); upto(); n += 1; time.sleep(.02)
print("asked", n, "times")
