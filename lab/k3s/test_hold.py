# The held connection writes the evidence of a swap. Each server here misbehaves in one way, and hold() must write that down.
import contextlib, os, socket, sys, threading, time, unittest, warnings
sys.path.insert(0, os.path.dirname(os.path.abspath(__file__)))
import clients
warnings.simplefilter("ignore", ResourceWarning)      # hold() leaves its one connection to the end of the program
def serve(answers, end):
    "Speaks like the memory pod: one (number, token, seconds to wait) per request. After the last one it closes, or says nothing more."
    s = socket.create_server(("127.0.0.1", 0)); kept = []
    def talk(c):
        with contextlib.suppress(OSError), c.makefile("rb") as f:
            left = list(answers)
            for line in f:
                if line == b"crc\n": c.sendall(b"0 1 t k 4 crc-ok\n"); continue
                if not left: return c.shutdown(socket.SHUT_RDWR) if end == "close" else None
                n, token, wait = left.pop(0); time.sleep(wait); c.sendall(f"{n} 1 {token} k 4 -\n".encode())
    def run():
        with contextlib.suppress(OSError):
            while True: c, _ = s.accept(); kept.append(c); threading.Thread(target=talk, args=(c,), daemon=True).start()
    threading.Thread(target=run, daemon=True).start(); return s, kept
class Hold(unittest.TestCase):
    def hold(self, numbers, tokens={}, waits={}, ask=None, end="close", wait=5):
        "holds until it has `ask` good answers, or until it gives up; returns what it noted"
        s, kept = serve([(n, tokens.get(i, "a"), waits.get(i, 0)) for i, n in enumerate(numbers)], end)
        old, port = clients.HELD["memory"], clients.PORTS["memory"]; clients.HELD["memory"], clients.PORTS["memory"] = (lambda h: clients.memory(h, wait)), s.getsockname()[1]
        out = {}; ask = len(numbers) if ask is None else ask
        try: clients.hold("127.0.0.1", "memory", lambda: out["memory"]["good"] >= ask, out)
        finally: clients.HELD["memory"], clients.PORTS["memory"] = old, port; s.close(); [c.close() for c in kept]
        return out["memory"]
    def test_good(self):
        before = clients.now(); o = self.hold([5, 6, 7, 8])
        self.assertEqual({k: o[k] for k in ("good", "first", "last", "ids", "holes", "slow", "error", "crc")}, dict(good=4, first=5, last=8, ids=1, holes=0, slow=[], error="", crc=["crc-ok", "crc-ok"]))
        self.assertTrue(before <= o["at"] <= o["last_at"] <= clients.now(), o)
    def test_numbers(self):
        for name, numbers, holes in (("one missing", [1, 2, 4, 5], 1), ("one twice", [1, 2, 2, 3], 1), ("two swapped", [1, 3, 2, 4], 3), ("back to the start", [7, 8, 1, 2], 1)):
            with self.subTest(name): o = self.hold(numbers); self.assertEqual((o["holes"], o["good"], o["last"]), (holes, 4, numbers[-1]))
    def test_another_process_answers(self):
        o = self.hold([1, 2, 3, 4], tokens={2: "b", 3: "b"}); self.assertEqual((o["ids"], o["id"], o["holes"]), (2, "1@b", 0))
    def test_slow(self):
        o = self.hold([1, 2, 3], waits={1: 1.2}); self.assertEqual(len(o["slow"]), 1); self.assertGreater(o["slow"][0][1], 1.15); self.assertLess(o["slow"][0][1], 3)
    def test_silent(self):
        o = self.hold([1, 2], ask=3, end="hang", wait=.5); self.assertEqual(o["good"], 2); self.assertIn("TimeoutError", o["error"]); self.assertGreater(o["error_at"], o["last_at"]); self.assertEqual(o["crc"], ["crc-ok"])
    def test_closed(self):
        o = self.hold([1, 2], ask=3); self.assertEqual(o["good"], 2); self.assertIn("EOFError", o["error"]); self.assertIn("error_at", o)
if __name__ == "__main__": unittest.main()
