# Does the client notice when nobody answers? And does its second connection leave the counter of the first alone?
import contextlib, importlib.util, os, socket, subprocess, sys, threading, time, unittest
H = os.path.dirname(os.path.abspath(__file__)); spec = importlib.util.spec_from_file_location("clients", os.path.join(H, "clients.py")); clients = importlib.util.module_from_spec(spec); spec.loader.exec_module(clients)
# macOS has no sched_getaffinity, and the program answers with its number of CPUs.
START = "import os, runpy, sys; os.sched_getaffinity = getattr(os, 'sched_getaffinity', lambda _: {0}); sys.argv = sys.argv[1:]; runpy.run_path(sys.argv[0], run_name='__main__')"
class Relay:
    "Accepts every connection and then closes it, or says nothing: what a relay does when the machine behind it is away."
    def __init__(self, silent): self.s = socket.create_server(("127.0.0.1", 0)); self.port = self.s.getsockname()[1]; self.silent, self.kept = silent, []; threading.Thread(target=self.run, daemon=True).start()
    def run(self):
        while True:
            try: c, _ = self.s.accept()
            except OSError: return
            self.kept.append(c) if self.silent else c.close()
class Test(unittest.TestCase):
    def test_a_relay_is_no_answer(self):
        for silent in (False, True):
            r = Relay(silent)
            for app in clients.APPS:
                with self.subTest(app, silent=silent):
                    clients.PORTS[app] = r.port
                    with self.assertRaises(Exception): clients.hello("127.0.0.1", app)
            r.s.close()
    def test_second_connection_leaves_the_counter(self):
        s = socket.create_server(("127.0.0.1", 0)); port = s.getsockname()[1]; s.close()
        p = subprocess.Popen([sys.executable, "-I", "-c", START, os.path.join(H, "../guest/holder.py"), str(port), "1"], stdout=subprocess.PIPE)
        try:
            p.stdout.readline(); clients.PORTS["memory"] = port; ask = clients.memory("127.0.0.1", 5)
            a = ask(); clients.hello("127.0.0.1", "memory"); b = ask(); self.assertEqual((b[0], b[1]), (a[0] + 1, a[1])); self.assertEqual(ask.check(), "crc-ok")
        finally: p.kill(); p.wait(); p.stdout.close()
    def holder(self):
        s = socket.create_server(("127.0.0.1", 0)); port = s.getsockname()[1]; s.close()
        p = subprocess.Popen([sys.executable, "-I", "-c", START, os.path.join(H, "../guest/holder.py"), str(port), "1"], stdout=subprocess.PIPE); p.stdout.readline(); return p, port
    def test_push_counts_and_ends(self):
        p, port = self.holder()
        try: clients.WEB = f"127.0.0.1:{port}"; ask = clients.push("127.0.0.1", 5); a, b = ask(), ask(); self.assertEqual((a[0], b), (1, (2, a[1])))
        finally: p.kill(); p.wait(); p.stdout.close()
        with self.assertRaises(Exception):
            for _ in range(100): ask()               # what was sent before may still come, but it must end
    def test_push_in_other_pieces(self):
        "A proxy cuts the stream where it likes, also in the middle of a line. And an answer of the proxy itself is no stream."
        good = b"HTTP/1.1 200 OK\r\nA: b\r\n\r\n3\r\n1 7\r\nc\r\n x\n2 7 x\n3 7\r\n3\r\n x\n\r\n0\r\n\r\n"
        for text, want in ((good, [(1, "7@x"), (2, "7@x"), (3, "7@x")]), (b"HTTP/1.1 404 Not Found\r\n\r\n", None)):
            s = socket.create_server(("127.0.0.1", 0)); clients.WEB = "127.0.0.1:%d" % s.getsockname()[1]
            def serve(): c, _ = s.accept(); c.recv(999); c.sendall(text); c.close()
            t = threading.Thread(target=serve); t.start()
            if want is None: self.assertRaises(RuntimeError, clients.push, "127.0.0.1", 5)
            else: ask = clients.push("127.0.0.1", 5); self.assertEqual([ask() for _ in want], want); self.assertRaises(EOFError, ask)
            t.join(); s.close()
    def test_the_last_checksum_may_take_a_while(self):
        s = socket.create_server(("127.0.0.1", 0)); slow = []; old = (clients.HELD, clients.APPS, clients.PORTS["memory"], clients.LAST)
        def answer(c):
            with contextlib.suppress(OSError):
                for n, l in enumerate(c.makefile("rb"), 1):
                    if l == b"crc\n" and n > 1: time.sleep(6); slow.append(1)
                    c.sendall(b"%d 7 x k 4 crc-ok\n" % n)
        def serve():
            with contextlib.suppress(OSError):
                while True: threading.Thread(target=answer, args=(s.accept()[0],), daemon=True).start()
        threading.Thread(target=serve, daemon=True).start(); clients.HELD, clients.APPS, clients.PORTS["memory"] = dict(memory=clients.memory), {}, s.getsockname()[1]
        try:
            clients.T0 = time.time(); self.assertEqual(clients.main("127.0.0.1", "/none", 1)["held"]["memory"]["crc"], ["crc-ok", "crc-ok"])
            clients.LAST = 1; clients.T0 = time.time(); r = clients.main("127.0.0.1", "/none", 1); self.assertEqual(r["held"]["memory"]["crc"], ["crc-ok"]); self.assertLess(r["seconds"], 1.5)
        finally: clients.HELD, clients.APPS, clients.PORTS["memory"], clients.LAST = old; s.close()
    def test_a_stall_of_this_computer_is_noted(self):
        out = []; end = time.time() + 1.2; real = time.sleep; naps = iter([.05] * 5 + [.7] + [.05] * 99)
        clients.T0 = time.time(); clients.time.sleep = lambda s: real(next(naps) if s == .05 else s)
        try: clients.pulse(lambda: time.time() > end, out)
        finally: clients.time.sleep = real
        self.assertEqual(len(out), 1); self.assertGreater(out[0][1], .65); self.assertGreater(out[0][0], .2)
    def test_an_outage_counts_from_the_first_attempt_that_failed(self):
        s = socket.create_server(("127.0.0.1", 0)); port = s.getsockname()[1]; quiet = []; stop = []; out = {}
        def answer(c):
            with contextlib.suppress(OSError):
                while c.recv(99): c.sendall(b"" if quiet else b"+PONG\r\n")
        def serve():
            with contextlib.suppress(OSError):
                while True: threading.Thread(target=answer, args=(s.accept()[0],), daemon=True).start()
        threading.Thread(target=serve, daemon=True).start(); old = clients.PORTS["valkey"]; clients.PORTS["valkey"] = port
        try:
            t = threading.Thread(target=clients.fresh, args=("127.0.0.1", "valkey", lambda: stop, out)); t.start(); time.sleep(1); down = clients.now(); quiet.append(1); time.sleep(3); up = clients.now(); quiet.clear(); time.sleep(2.5)
            stop.append(1); t.join()
        finally: clients.PORTS["valkey"] = old; s.close()
        (_, a), (gone, b), (back, c) = out["valkey"]["changes"]; self.assertEqual((a, b, c, out["valkey"]["failed_from"]), (True, False, True, "start"))
        self.assertLess(abs(gone - down), .5); self.assertLess(0, back - up); self.assertLess(back - up, 2.5)
    def test_neighbor_ends_when_the_other_container_is_gone(self):
        p, port = self.holder(); n = subprocess.Popen([sys.executable, "-I", os.path.join(H, "../guest/neighbor.py"), str(port)], stderr=subprocess.PIPE)
        try: time.sleep(1.5); self.assertIsNone(n.poll()); p.kill(); self.assertEqual(n.wait(5), 1)
        finally: [(x.kill(), x.wait()) for x in (p, n)]; p.stdout.close(); n.stderr.close()
    def more(self, code=""):
        s = socket.create_server(("127.0.0.1", 0)); port = s.getsockname()[1]; s.close(); procs = []
        def start(*args): procs.append(subprocess.Popen([sys.executable, "-I", "-c", code + START, os.path.join(H, "../guest", args[0]), str(port), *args[1:], "more"], stdout=subprocess.PIPE, stderr=subprocess.PIPE)); return procs[-1]
        def end():
            for p in procs: p.kill(); p.wait(); p.stdout.close(); p.stderr.close()
            subprocess.run(["ipcrm", "-M", str(port), "-S", str(port)], check=True)
        self.addCleanup(end); start("holder.py", "1", "private").stdout.readline(); return port, start
    def test_crc_reads_all_of_it(self):
        "A deleted file and shared memory. Each is spoiled by one byte after a while."
        file = "import os, threading\ndef spoil():\n    for f in range(3, 20):\n        try: os.fstat(f).st_size == 2 << 20 and os.pwrite(f, b'%c' % (os.pread(f, 1, 1 << 20)[0] ^ 1), 1 << 20)\n        except OSError: pass\nthreading.Timer(1.5, spoil).start()\n"
        for what, code in (("nothing", ""), ("file", file), ("memory", "")):
            with self.subTest(what):
                port, _ = self.more(code); clients.PORTS["memory"] = port; ask = clients.memory("127.0.0.1", 5); self.assertEqual(ask.check(), "crc-ok")
                if what == "memory": import ctypes; C = ctypes.CDLL(None); C.shmat.restype = ctypes.c_void_p; C.shmat.argtypes = [ctypes.c_int, ctypes.c_void_p, ctypes.c_int]; m = (ctypes.c_char * (1 << 20)).from_address(C.shmat(C.shmget(port, 0, 0), None, 0)); m[-1] = bytes([m[-1][0] ^ 1])
                time.sleep(2); self.assertEqual(ask.check(), "crc-ok" if what == "nothing" else "CRC-BAD")
    def test_both_end_when_they_are_told_to(self):
        "By themselves and not by the default action: the first process of a container has none."
        port, start = self.more(); n = start("neighbor.py"); time.sleep(1.5)
        h = subprocess.Popen([sys.executable, "-I", "-c", START, os.path.join(H, "../guest/holder.py"), "0", "1"], stdout=subprocess.PIPE); h.stdout.readline()
        self.addCleanup(h.kill)
        for p in (n, h): p.terminate(); self.assertEqual(p.wait(5), 0)
        h.stdout.close()
    def test_neighbor_ends_when_the_semaphore_is_not_shared(self):
        port, start = self.more(); n = start("neighbor.py"); time.sleep(2); self.assertIsNone(n.poll())
        import ctypes, struct; C = ctypes.CDLL(None); i = C.semget(port, 1, 0)
        for _ in range(3000): C.semop(i, struct.pack("Hhh", 0, -1, 0o4000), 1); time.sleep(.0005)     # takes what the neighbor should find
        self.assertEqual(n.wait(5), 1); self.assertIn(b"the semaphore is not shared", n.stderr.read())
    def test_neighbor_ends_when_one_of_its_two_connections_breaks(self):
        for broken in ("hi", "GET"):
            with self.subTest(broken):
                s = socket.create_server(("127.0.0.1", 0)); stop = []
                def talk(c):
                    f = c.makefile("rb"); push = f.readline().startswith(b"GET"); i = 0
                    if push: f.readline(); c.sendall(b"HTTP/1.1 200 OK\r\n\r\n")
                    while not stop or push != (broken == "GET"):
                        i += 1; c.sendall(b"6\r\n%d 1 x\n\r\n" % i if push else b"1 1 x\n"); time.sleep(.1) if push else f.readline()
                    c.shutdown(2)
                def quiet(c):
                    with contextlib.suppress(OSError): talk(c)       # the neighbor ended first, as it should
                def serve():
                    for _ in range(2): threading.Thread(target=quiet, args=(s.accept()[0],), daemon=True).start()
                threading.Thread(target=serve, daemon=True).start()
                n = subprocess.Popen([sys.executable, "-I", os.path.join(H, "../guest/neighbor.py"), str(s.getsockname()[1])], stderr=subprocess.PIPE)
                try: time.sleep(1.5); self.assertIsNone(n.poll()); stop.append(1); self.assertEqual(n.wait(5), 1); self.assertIn({"hi": b"ask", "GET": b"listen"}[broken], n.stderr.read())
                finally: n.kill(); n.wait(); n.stderr.close(); s.close()
if __name__ == "__main__": unittest.main()
