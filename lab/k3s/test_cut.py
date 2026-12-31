# The power cut and its judge. One good result is built here, then damaged in one place at a time.
import copy, json, os, subprocess, sys, tempfile, threading, time, unittest
H = os.path.dirname(os.path.abspath(__file__)); sys.path.insert(0, H)
import cutjudge
from judge import WANT
def pods(tag): return [dict(ns="x", name=f"{n}-{i}", ready=True, containers=[[f"{tag}{i}", 0]]) for i, n in enumerate(WANT)]
GOOD = dict(before=dict(kernel="7.3.11-300.fc45", boot="b1", cpus="0-3", pods=pods("old")), after=dict(kernel="7.3.11-300.fc45", boot="b2", cpus="0-3", pods=pods("new")),
            left=dict(images=0, hold=0, criu_tables=0, paused=0, failed_units=[], plan=[], id=""), marks=dict(cut=1000.0, start=1001.0, ready=1051.0), db=dict(confirmed=100, found=101, result="ok"))
class Judge(unittest.TestCase):
    def folder(self, t, drop=None, **change):
        d = copy.deepcopy(GOOD)
        for k, f in change.items(): f(d[k])
        for k, v in d.items():
            if k != drop:
                with open(f"{t}/{k}.json", "w") as h: json.dump(v, h)
        return t
    def bad(self, word, **k):
        with tempfile.TemporaryDirectory() as t: r = cutjudge.judge(self.folder(t, **k))["result"]
        self.assertNotEqual(r, "ok"); self.assertIn(word, r)
    def test_good(self):
        with tempfile.TemporaryDirectory() as t: self.assertEqual(cutjudge.judge(self.folder(t)), dict(result="ok", kernels="7.3.11>7.3.11", commits=100, ready_s=50.0))
    def test_missing(self):
        for k in GOOD:
            with self.subTest(k): self.bad("no " + k, drop=k)
    def test_never_cut(self): self.bad("never cut", marks=lambda m: m.update(cut=None))
    def test_same_boot(self): self.bad("same boot", after=lambda a: a.update(boot="b1"))
    def test_cpus(self): self.bad("cpus", after=lambda a: a.update(cpus="0"))
    def test_pods(self):
        self.bad("before", before=lambda b: b["pods"].pop()); self.bad("before", before=lambda b: b["pods"][2].update(ready=False))
        self.bad("ready after", after=lambda a: a["pods"].pop()); self.bad("ready after", after=lambda a: a["pods"][2].update(ready=False))
    def test_old_memory_came_back(self): self.bad("1 containers from before", after=lambda a: a["pods"][3].update(containers=[["old3", 0]]))
    def test_restored_boot(self): self.bad("normal boot", left=lambda l: l.update(id="kernelswap.id=ab"))
    def test_a_failed_restore_stays_in_its_boot(self):
        good = dict(marks=lambda m: m.update(stays=True), left=lambda l: l.update(id="kernelswap.id=ab"), after=lambda a: a.update(kernel="7.2.11-300.fc45"))
        with tempfile.TemporaryDirectory() as t: self.assertEqual(cutjudge.judge(self.folder(t, **good))["result"], "ok")
        self.bad("not the boot of the swap", **{**good, "left": lambda l: None}); self.bad("not the boot of the swap", **{**good, "after": lambda a: None}); self.bad("normal boot", **{**good, "marks": lambda m: None})
    def test_left_behind(self):
        for k, v in dict(images=3, hold=1, criu_tables=2, paused=1, failed_units=["k3s.service"], plan=["used"]).items():
            with self.subTest(k): self.bad("left behind: " + k, left=lambda l: l.update({k: v}))
    def test_database(self): self.bad("database: gone", db=lambda d: d.update(result="gone"))
    def test_exit_code(self):
        for change, code in (({}, 0), (dict(db=lambda d: d.update(result="gone")), 1)):
            with tempfile.TemporaryDirectory() as t: self.assertEqual(subprocess.run([sys.executable, "-I", cutjudge.__file__, self.folder(t, **change), "r", "seal", "0", t + "/x.csv"], capture_output=True).returncode, code)
class Watch(unittest.TestCase):
    def cut(self, lines, text="step seal", delay=0.0, limit=3, before="1.0 [ 5.1] kernel-swap: step seal\n"):
        "a sleeping process stands in for the machine; returns the watcher's exit code, if the machine died, and how long after the last line"
        with tempfile.TemporaryDirectory() as t:
            with open(t + "/log", "w") as h: h.write(before)
            vm = subprocess.Popen([sys.executable, "-Ic", "import signal, time; signal.signal(15, signal.SIG_IGN); print(1, flush=True); time.sleep(60)"], stdout=subprocess.PIPE); vm.stdout.readline()
            with open(t + "/pid", "w") as h: h.write(str(vm.pid))
            w = subprocess.Popen([sys.executable, "-I", H + "/watch.py", t + "/log", t + "/pid", text, str(delay), str(limit)], stdout=subprocess.PIPE, stderr=subprocess.PIPE, text=True); w.stderr.readline()
            with open(t + "/log", "a", buffering=1) as h:
                for l in lines: h.write(l); h.flush(); time.sleep(.15)
            wrote = time.time() - .15; out = w.communicate()[0]; dead = vm.wait(5) == -9 if out else vm.poll() is not None; vm.kill(); vm.wait(); vm.stdout.close(); return w.returncode, dead, (float(out) - wrote if out else None)
    def test_cuts_at_the_step(self): r = self.cut(["2.0 [ 9.1] kernel-swap: step se", "al\n"]); self.assertEqual(r[:2], (0, True)); self.assertLess(r[2], 5)
    def test_waits_for_the_delay(self): r = self.cut(["2.0 [ 9.1] kernel-swap: step seal\n"], delay=.7); self.assertEqual(r[:2], (0, True)); self.assertGreater(r[2], .65)
    def test_old_lines_and_longer_names_do_not_count(self): self.assertEqual(self.cut(["2.0 [ 9.1] kernel-swap: step sealing\n", "2.1 [9.2] kernel-swap: step seal"], limit=1.5), (1, False, None))
if __name__ == "__main__": unittest.main()
