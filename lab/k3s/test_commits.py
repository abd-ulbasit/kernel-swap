# The check of the database, and the two programs around it against a small stand-in for Postgres: the writer before a power cut and the check after it.
import contextlib, json, os, socket, struct, subprocess, sys, tempfile, threading, time, unittest
H = os.path.dirname(os.path.abspath(__file__)); sys.path.insert(0, H)
from commits import judge
R = lambda n: list(range(1, n + 1))
# commits.py asks a fixed port of the real node. Here it gets the port of the stand-in.
START = "import runpy, sys; sys.path.insert(0, sys.argv[1]); import clients; clients.PORTS['postgres'] = int(sys.argv[2]); sys.argv = sys.argv[3:]; runpy.run_path(sys.argv[0], run_name='__main__')"
class Postgres:
    "Says yes to everyone and keeps one table of numbers. It can hang up after some commits, refuse the first reads, or ask the writer to stop."
    def __init__(self, rows=(), die_after=None, refuse=0, stop_at=None, flag=None):
        self.rows, self.die_after, self.refuse, self.stop_at, self.flag = list(rows), die_after, refuse, stop_at, flag
        self.s = socket.create_server(("127.0.0.1", 0)); self.port = self.s.getsockname()[1]; threading.Thread(target=self.run, daemon=True).start()
    def run(self):
        while True:
            try: c, _ = self.s.accept()
            except OSError: return
            threading.Thread(target=self.talk, args=(c,), daemon=True).start()
    def talk(self, c):
        say = lambda t, d: c.sendall(t + struct.pack(">i", len(d) + 4) + d)
        with contextlib.suppress(OSError, struct.error), c, c.makefile("rb") as f:
            f.read(struct.unpack(">i", f.read(4))[0] - 4); say(b"Z", b"I")
            while f.read(1):
                q = f.read(struct.unpack(">i", f.read(4))[0] - 4)[:-1].decode()
                if q.startswith("drop"): self.rows.clear()
                if q.startswith("insert"):
                    if len(self.rows) == self.die_after: return c.shutdown(socket.SHUT_RDWR)
                    self.rows.append(int(q.split("(")[1].split(")")[0]))
                    if len(self.rows) == self.stop_at: open(self.flag, "w").close()
                if q.startswith("select"):
                    if self.refuse: self.refuse -= 1; say(b"E", b"the database is starting\0"); continue
                    for r in self.rows: b = str(r).encode(); say(b"D", struct.pack(">hi", 1, len(b)) + b)
                say(b"Z", b"I")
def commits(db, *args): return subprocess.run([sys.executable, "-I", "-c", START, H, str(db.port), os.path.join(H, "commits.py"), args[0], "127.0.0.1", *args[1:]], env={**os.environ, "KS_RUN": "r7"}, capture_output=True, text=True, timeout=20)
def load(path):
    with open(path) as h: return json.load(h)
class T(unittest.TestCase):
    def setUp(self): t = tempfile.TemporaryDirectory(); self.addCleanup(t.cleanup); self.d = t.name; self.state, self.flag = t.name + "/confirmed.json", t.name + "/stop"
    def db(self, **k): d = Postgres(**k); self.addCleanup(d.s.close); return d
    def test_good(self): self.assertEqual((judge(100, R(100)), judge(100, R(101))), ("ok", "ok"))
    def test_bad(self):
        for name, c, rows in (("lost the last", 100, R(99)), ("back in time", 100, R(40)), ("hole", 100, R(50) + list(range(52, 102))), ("empty", 100, []), ("too few", 5, R(5)), ("more than sent", 100, R(103)), ("odd tail", 100, R(100) + [102]), ("twice", 100, R(100) + [100])):
            with self.subTest(name): self.assertNotEqual(judge(c, rows), "ok")
    def test_writer_ends_when_told(self):
        db = self.db(stop_at=25, flag=self.flag); before = time.time(); r = commits(db, "write", self.state, self.flag)
        w = load(self.d + "/writer.json"); self.assertEqual((r.returncode, load(self.state), w["confirmed"], w["run"], w["stopped"], db.rows), (0, dict(confirmed=25, run="r7"), 25, "r7", "", R(25)))
        self.assertTrue(before < w["last"] <= w["at"] <= time.time(), w)
    def test_writer_says_why_and_when_it_stopped(self):
        db = self.db(die_after=30); r = commits(db, "write", self.state, self.flag); w = load(self.d + "/writer.json")
        self.assertEqual((load(self.state)["confirmed"], w["confirmed"]), (30, 30)); self.assertIn("EOFError", w["stopped"]); self.assertIn("writer stopped at 30 EOFError", r.stdout); self.assertLessEqual(w["last"], w["at"])
    def test_writer_that_never_committed(self):
        db = self.db(die_after=0); commits(db, "write", self.state, self.flag); w = load(self.d + "/writer.json"); self.assertEqual((w["confirmed"], w["last"]), (0, None)); self.assertIn("EOFError", w["stopped"])
    def check(self, rows, confirmed, **k):
        with open(self.state, "w") as h: json.dump(dict(confirmed=confirmed, run="of the writer"), h)
        r = commits(self.db(rows=rows, **k), "check", self.state, self.d + "/db.json"); return r.returncode, load(self.d + "/db.json")
    def test_check_reads_the_database(self):
        self.assertEqual(self.check(R(101), 100), (0, dict(confirmed=100, found=101, result="ok", run="r7")))
        code, db = self.check(R(40), 100); self.assertEqual((code, db["confirmed"], db["found"]), (1, 100, 40)); self.assertIn("40 rows", db["result"])
        code, db = self.check(R(100) + [100], 100); self.assertEqual((code, db["found"]), (1, 101)); self.assertNotEqual(db["result"], "ok")
    def test_check_waits_for_the_database(self): self.assertEqual(self.check(R(30), 30, refuse=1), (0, dict(confirmed=30, found=30, result="ok", run="r7")))
if __name__ == "__main__": unittest.main()
