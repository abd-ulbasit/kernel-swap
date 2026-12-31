# The second container of the memory pod. It holds one connection to the first one over the pod's own loopback and asks all the time.
# When that connection breaks, stays silent for a minute, or another process answers, it ends. Kubernetes counts that as a restart,
# and so the judge sees it. A swap brings the containers back one after the other, so the first one back must not be told "nobody listens here".
# usage: neighbor.py <port>
import socket, sys, time
while True:                                          # the first container fills its memory before it listens
    try: s = socket.create_connection(("127.0.0.1", int(sys.argv[1])), timeout=60); break
    except OSError: time.sleep(.5)
f = s.makefile("rb"); first = None
while True:
    s.sendall(b"hi\n"); answer = f.readline().split()
    if len(answer) < 3: sys.exit("the other container closed the connection")
    first = first or answer[2]
    if answer[2] != first: sys.exit("another process answers")
    time.sleep(.02)
