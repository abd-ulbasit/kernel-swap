# Does the client notice when nobody answers? And does its second connection leave the counter of the first alone?
import contextlib, importlib.util, os, socket, sys, threading, time, unittest
H = os.path.dirname(os.path.abspath(__file__)); spec = importlib.util.spec_from_file_location("clients", os.path.join(H, "clients.py")); clients = importlib.util.module_from_spec(spec); spec.loader.exec_module(clients)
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
            r = Relay(silent); said = {}
            def ask(app):
                try: clients.hello("127.0.0.1", app); said[app] = "an answer"
                except Exception: said[app] = "none"
            clients.PORTS.update(dict.fromkeys(clients.APPS, r.port)); ts = [threading.Thread(target=ask, args=(a,)) for a in clients.APPS]      # side by side: a silent one takes 2 s
            [t.start() for t in ts]; [t.join() for t in ts]
            with self.subTest(silent=silent): self.assertEqual(said, dict.fromkeys(clients.APPS, "none"))
            r.s.close()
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
        s = socket.create_server(("127.0.0.1", 0)); old = (clients.HELD, clients.APPS, clients.PORTS["memory"], clients.LAST)
        def answer(c):
            with contextlib.suppress(OSError):
                for n, l in enumerate(c.makefile("rb"), 1):
                    if l == b"crc\n" and n > 1: time.sleep(1)
                    c.sendall(b"%d 7 x k 4 crc-ok\n" % n)
        def serve():
            with contextlib.suppress(OSError):
                while True: threading.Thread(target=answer, args=(s.accept()[0],), daemon=True).start()
        threading.Thread(target=serve, daemon=True).start(); clients.HELD, clients.APPS, clients.PORTS["memory"] = dict(memory=clients.memory), {}, s.getsockname()[1]
        self.assertGreaterEqual(clients.LAST, 30)                    # reading 500 MiB once more has taken over 5 s on a busy computer
        try:
            clients.T0 = time.time(); self.assertEqual(clients.main("127.0.0.1", "/none", 1)["held"]["memory"]["crc"], ["crc-ok", "crc-ok"])
            clients.LAST = .3; clients.T0 = time.time(); r = clients.main("127.0.0.1", "/none", 1); self.assertEqual(r["held"]["memory"]["crc"], ["crc-ok"]); self.assertLess(r["seconds"], 1.5)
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
if __name__ == "__main__": unittest.main()
