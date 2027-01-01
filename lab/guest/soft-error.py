"""What does "host unreachable" do to a connection that does not wait? One kernel, two networks, one TCP connection, run as root on the lab machine.
An idle connection keeps the error until the next answer, and a program that asks gets it once. One that waits gets its answer at once, and that
takes the error away. So only ends that wait may be told. Result: results/raw/nudge/soft-error.txt"""
import errno, os, socket, struct, subprocess, time
REPAIR, QUEUE, SEQ = 19, 20, 21; A, B = "10.99.0.1", "10.99.0.2"
sh = lambda c: subprocess.run(c, shell=True, check=True)
def enter(ns):
    with open(f"/run/netns/{ns}") as f: os.setns(f.fileno(), os.CLONE_NEWNET)
def csum(b): s = sum(struct.unpack("!%dH" % (len(b) // 2), b)); s = (s >> 16) + (s & 0xffff); return ~(s + (s >> 16)) & 0xffff
def message(c, seq):
    "quotes a packet of the client with this number, as the tool does"
    ip = bytearray(struct.pack("!BBHHHBBH4s4s", 0x45, 0, 40, 0, 0x4000, 64, 6, 0, *(socket.inet_aton(x[0]) for x in (c.getsockname(), c.getpeername())))); ip[10:12] = struct.pack("!H", csum(bytes(ip)))
    b = bytearray(struct.pack("!BBHI", 3, 1, 0, 0) + bytes(ip) + struct.pack("!HHI", c.getsockname()[1], c.getpeername()[1], seq)); b[2:4] = struct.pack("!H", csum(bytes(b))); return bytes(b)
def number(c):
    "the number of the next byte that the client sends"
    c.setsockopt(6, REPAIR, 1); c.setsockopt(6, QUEUE, 2); n = c.getsockopt(6, SEQ); c.setsockopt(6, QUEUE, 0); c.setsockopt(6, REPAIR, -1); return n & 0xffffffff
asks = lambda c: (lambda e: errno.errorcode.get(e, "no error"))(c.getsockopt(socket.SOL_SOCKET, socket.SO_ERROR))
sh("ip netns del se-a 2>/dev/null; ip netns del se-b 2>/dev/null; ip netns add se-a; ip netns add se-b; ip link add se0 netns se-a type veth peer name se0 netns se-b")
for ns, a in (("se-a", A), ("se-b", B)): sh(f"ip -n {ns} addr add {a}/24 dev se0; ip -n {ns} link set se0 up")
try:
    time.sleep(1); enter("se-a"); l = socket.create_server((A, 7500)); raw = socket.socket(socket.AF_INET, socket.SOCK_RAW, socket.IPPROTO_ICMP)
    enter("se-b"); c = socket.create_connection((A, 7500)); s = l.accept()[0]; c.settimeout(60)
    def round_trip(): c.sendall(b"x"); s.recv(1); s.sendall(b"y"); c.recv(1)
    print(os.uname().release); round_trip(); print("before:", asks(c))
    n = number(c); raw.sendto(message(c, n), (B, 0)); time.sleep(.1); print("idle, one message:", asks(c)); print("asked again:", asks(c)); round_trip(); print("the connection still works")
    n = number(c); raw.sendto(message(c, n), (B, 0)); time.sleep(.1); round_trip(); print("idle, one message, then one answer:", asks(c))
    n = number(c); sh("ip netns exec se-a nft 'add table ip se; add chain ip se in { type filter hook input priority 0; }; add rule ip se in tcp dport 7500 drop'")
    c.sendall(b"x"); time.sleep(8); sh("ip netns exec se-a nft delete table ip se"); start = time.time()
    for _ in range(12): raw.sendto(message(c, n), (B, 0)); time.sleep(.01)
    s.recv(1); s.sendall(b"y"); c.recv(1); print(f"waiting for 8 s, then twelve messages: answer after {time.time() - start:.1f} s,", asks(c))
finally: sh("ip netns del se-a; ip netns del se-b")
