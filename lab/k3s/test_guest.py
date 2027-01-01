# The stand-in for the pods, holder.py and neighbor.py in lab/guest, run as they are.
import contextlib, fcntl, importlib.util, os, socket, subprocess, sys, tempfile, threading, time, unittest
H = os.path.dirname(os.path.abspath(__file__)); spec = importlib.util.spec_from_file_location("clients", os.path.join(H, "clients.py")); clients = importlib.util.module_from_spec(spec); spec.loader.exec_module(clients)
# macOS has no sched_getaffinity, and the program answers with its number of CPUs.
START = "import os, runpy, sys; os.sched_getaffinity = getattr(os, 'sched_getaffinity', lambda _: {0}); sys.argv = sys.argv[1:]; runpy.run_path(sys.argv[0], run_name='__main__')"
class Test(unittest.TestCase):
    def holder(self):
        s = socket.create_server(("127.0.0.1", 0)); port = s.getsockname()[1]; s.close()
        p = subprocess.Popen([sys.executable, "-I", "-c", START, os.path.join(H, "../guest/holder.py"), str(port), "1"], stdout=subprocess.PIPE); self.assertEqual(p.stdout.readline(), b"ready\n"); return p, port
    def test_second_connection_leaves_the_counter(self):
        p, port = self.holder()
        try:
            clients.PORTS["memory"] = port; ask = clients.memory("127.0.0.1", 5)
            a = ask(); clients.hello("127.0.0.1", "memory"); b = ask(); self.assertEqual((b[0], b[1]), (a[0] + 1, a[1])); self.assertEqual(ask.check(), "crc-ok")
        finally: p.kill(); p.wait(); p.stdout.close()
    def test_push_counts_and_ends(self):
        p, port = self.holder()
        try: clients.WEB = f"127.0.0.1:{port}"; ask = clients.push("127.0.0.1", 5); a, b = ask(), ask(); self.assertEqual((a[0], b), (1, (2, a[1])))
        finally: p.kill(); p.wait(); p.stdout.close()
        with self.assertRaises(Exception):
            for _ in range(100): ask()               # what was sent before may still come, but it must end
    def shared_memory(self):
        "macOS allows 4 MiB of it in all, and each holder keeps 1 MiB. Two copies of this file side by side failed with 'connection refused'. So they take turns."
        if hasattr(self, "lock"): return
        self.lock = open(os.path.join(tempfile.gettempdir(), "kernel-swap-test-shm.lock"), "w"); self.addCleanup(self.lock.close); fcntl.flock(self.lock, fcntl.LOCK_EX)
    def more(self, code=""):
        self.shared_memory(); s = socket.create_server(("127.0.0.1", 0)); port = s.getsockname()[1]; s.close(); procs = []
        def start(*args): procs.append(subprocess.Popen([sys.executable, "-I", "-c", code + START, os.path.join(H, "../guest", args[0]), str(port), *args[1:], "more"], stdout=subprocess.PIPE, stderr=subprocess.PIPE)); return procs[-1]
        def end():
            for p in procs: p.kill(); p.wait(); p.stdout.close(); p.stderr.close()
            subprocess.run(["ipcrm", "-M", str(port), "-S", str(port)], capture_output=True)
        self.addCleanup(end); self.assertEqual(start("holder.py", "1", "private").stdout.readline(), b"ready\n"); return port, start
    def test_crc_reads_all_of_it(self):
        "A deleted file and shared memory. Each is spoiled by one byte after a while."
        file = "import os, threading\ndef spoil():\n    for f in range(3, 20):\n        try: os.fstat(f).st_size == 2 << 20 and os.pwrite(f, b'%c' % (os.pread(f, 1, 1 << 20)[0] ^ 1), 1 << 20)\n        except OSError: pass\nthreading.Timer(1.5, spoil).start()\n"
        asked = []
        for what, code in (("nothing", ""), ("file", file), ("memory", "")):
            port, _ = self.more(code); clients.PORTS["memory"] = port; ask = clients.memory("127.0.0.1", 5); self.assertEqual(ask.check(), "crc-ok", what); asked.append((what, port, ask))
            if what == "memory": import ctypes; C = ctypes.CDLL(None); C.shmat.restype = ctypes.c_void_p; C.shmat.argtypes = [ctypes.c_int, ctypes.c_void_p, ctypes.c_int]; C.shmdt.argtypes = [ctypes.c_void_p]; at = C.shmat(C.shmget(port, 0, 0), None, 0); m = (ctypes.c_char * (1 << 20)).from_address(at); m[-1] = bytes([m[-1][0] ^ 1]); C.shmdt(at)      # or this process keeps it after the test
        time.sleep(2)                                    # once for all three
        for what, _, ask in asked:
            with self.subTest(what): self.assertEqual(ask.check(), "crc-ok" if what == "nothing" else "CRC-BAD")
    def test_both_end_when_they_are_told_to(self):
        "By themselves and not by the default action: the first process of a container has none."
        port, start = self.more(); n = start("neighbor.py"); time.sleep(1.5)
        h = subprocess.Popen([sys.executable, "-I", "-c", START, os.path.join(H, "../guest/holder.py"), "0", "1"], stdout=subprocess.PIPE); h.stdout.readline()
        self.addCleanup(h.kill)
        for p in (n, h): p.terminate(); self.assertEqual(p.wait(5), 0)
        h.stdout.close()
    def test_neighbor_ends_when_the_other_container_is_gone(self):
        p, port = self.holder(); n = subprocess.Popen([sys.executable, "-I", os.path.join(H, "../guest/neighbor.py"), str(port)], stderr=subprocess.PIPE)
        try: time.sleep(1.5); self.assertIsNone(n.poll()); p.kill(); self.assertEqual(n.wait(5), 1)
        finally: [(x.kill(), x.wait()) for x in (p, n)]; p.stdout.close(); n.stderr.close()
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
    def test_patience(self):
        "Where the pods have to stand still for minutes, nobody may give up before that. Without the word it is as before."
        s = socket.create_server(("127.0.0.1", 0)); kept = []           # accepts and says nothing
        def serve():
            with contextlib.suppress(OSError):
                while True: kept.append(s.accept()[0])
        threading.Thread(target=serve, daemon=True).start()
        for words, least, most in (({"PATIENCE": "2"}, 1.5, 6), ({}, 7, None)):
            with self.subTest(words):
                env = {k: v for k, v in os.environ.items() if k != "PATIENCE"} | words; t = time.time()
                n = subprocess.Popen([sys.executable, "-I", os.path.join(H, "../guest/neighbor.py"), str(s.getsockname()[1])], stderr=subprocess.PIPE, env=env)
                try:
                    if most: self.assertEqual(n.wait(most), 1); self.assertGreater(time.time() - t, least); self.assertIn(b"timed out", n.stderr.read())
                    else:
                        with self.assertRaises(subprocess.TimeoutExpired): n.wait(least)
                finally: n.kill(); n.wait(); n.stderr.close()
        for words, want in (({"PATIENCE": "900"}, "900.0"), ({}, "150.0")):
            env = {k: v for k, v in os.environ.items() if k != "PATIENCE"} | words
            say = "import sys; sys.path.insert(0, sys.argv[1]); import clients, inspect; print({inspect.signature(f).parameters['wait'].default for f in clients.HELD.values()})"
            self.assertEqual(subprocess.run([sys.executable, "-I", "-c", say, H], env=env, capture_output=True, text=True).stdout.strip(), "{" + want + "}")
        s.close()
if __name__ == "__main__": unittest.main()
