# The power cut and its judge. One good result is built here, then damaged in one place at a time.
import copy, json, os, random, subprocess, sys, tempfile, threading, time, unittest
H = os.path.dirname(os.path.abspath(__file__)); sys.path.insert(0, H)
import cutjudge, judge
from judge import WANT
def pods(tag): return [dict(ns="x", name=f"{n}-{i}", ready=True, containers=[[f"containerd://{tag}{i}", 0]] + [[f"containerd://{tag}second", 0]] * (n == "memory")) for i, n in enumerate(WANT)]
def node(tag, boot): return dict(kernel="7.3.11-300.fc45", boot=boot, cpus="0-3", pods=pods(tag), dns="10.43.0.1", web="404", rules=["10.42.0.7 iptables-nft -A FORWARD -j DROP"],
                                 output=[f"{c[0].split('//')[1]} pipe pipe" for p in pods(tag) for c in p["containers"]])
GOOD = dict(before=node("old", "b1"), after=node("new", "b2"), left=dict(images=0, hold=0, criu_tables=0, paused=0, failed_units=[], plan=[], id=""),
            marks=dict(cut=1000.0, start=1001.0, ready=1051.0, cpus="0-3"), db=dict(confirmed=100, found=101, result="ok"), confirmed=100, writer=dict(confirmed=100, last=999.9, stopped="", at=999.9))
class Judge(unittest.TestCase):
    def folder(self, t, drop=None, texts={}, **change):
        d = copy.deepcopy(GOOD)
        for k, f in change.items(): f(d[k])
        for k, v in d.items():
            if k != drop:
                with open(f"{t}/{k}.json", "w") as h: json.dump(v, h)
        for name, text in texts.items():
            with open(f"{t}/{name}", "w") as h: h.write(text)
        return t
    def result(self, step=None, **k):
        with tempfile.TemporaryDirectory() as t: return cutjudge.judge(self.folder(t, **k), step)["result"]
    def bad(self, word, step=None, **k): r = self.result(step, **k); self.assertNotEqual(r, "ok"); self.assertIn(word, r)
    def good(self, step=None, **k): self.assertEqual(self.result(step, **k), "ok")
    def test_good(self):
        with tempfile.TemporaryDirectory() as t: self.assertEqual(cutjudge.judge(self.folder(t)), dict(result="ok", kernels="7.3.11>7.3.11", commits=100, ready_s=50.0))
    def test_missing(self):
        for k in ("before", "after", "left", "marks", "db", "confirmed"):
            with self.subTest(k): self.bad("no " + k, drop=k)
    def test_never_cut(self): self.bad("never cut", marks=lambda m: m.update(cut=None))
    def test_same_boot(self): self.bad("same boot", after=lambda a: a.update(boot="b1"))
    def test_cpus(self): self.bad("cpus", after=lambda a: a.update(cpus="0"))
    def test_pods(self):
        self.bad("not the expected pods before", before=lambda b: b["pods"].pop()); self.bad("not the expected pods before", before=lambda b: b["pods"][2].update(ready=False))
        self.bad("ready after", after=lambda a: a["pods"].pop()); self.bad("ready after", after=lambda a: a["pods"][2].update(ready=False))
    def test_old_memory_came_back(self): self.bad("1 containers from before", after=lambda a: a["pods"][3].update(containers=[["containerd://old3", 0]]))
    def test_restored_boot(self): self.bad("normal boot", left=lambda l: l.update(id="kernelswap.id=ab"))
    def test_a_failed_restore_stays_in_its_boot(self):
        good = dict(marks=lambda m: m.update(stays=True), left=lambda l: l.update(id="kernelswap.id=ab"), after=lambda a: a.update(kernel="7.2.11-300.fc45"))
        with tempfile.TemporaryDirectory() as t: self.assertEqual(cutjudge.judge(self.folder(t, **good))["result"], "ok")
        self.bad("not the boot of the swap", **{**good, "left": lambda l: None}); self.bad("not the boot of the swap", **{**good, "after": lambda a: None}); self.bad("normal boot", **{**good, "marks": lambda m: None})
    def test_left_behind(self):
        for k, v in dict(images=3, hold=1, criu_tables=2, paused=1, failed_units=["k3s.service"], plan=["used"]).items():
            with self.subTest(k): self.bad("left behind: " + k, left=lambda l: l.update({k: v}))
    def test_database(self): self.bad("database: gone", db=lambda d: d.update(result="gone"))
    # From the third review: each of these was called good, or ended without a row.
    def test_the_node_is_as_after_a_reboot(self):
        self.bad("after: coredns says TimeoutError", after=lambda a: a.update(dns="TimeoutError")); self.bad("traefik 000", after=lambda a: a.update(web="000"))
        self.bad("after: no firewall rules", after=lambda a: a.update(rules=[])); self.bad("after: output of containers", after=lambda a: a["output"].__setitem__(0, "new0 /dev/null pipe"))
        self.bad("cpus 0-1 after", after=lambda a: a.update(cpus="0-1")); self.bad("cpus 0 before", before=lambda b: b.update(cpus="0"), after=lambda a: a.update(cpus="0"))
        self.good(marks=lambda m: m.pop("cpus"))                                                    # an old run: before and after are compared, no number is wanted
        self.bad("cpus 0-3 became 0", marks=lambda m: m.pop("cpus"), after=lambda a: a.update(cpus="0-2"))
    def test_old_container_runs_beside_the_new(self):
        self.bad("after: output of 11 running containers", after=lambda a: a["output"].append("old4 pipe pipe"))
        self.bad("1 containers from before the cut still run", after=lambda a: a["output"].append("old4 pipe pipe"))
        self.bad("1 containers from before the cut still run", after=lambda a: a["output"].__setitem__(3, "old4 pipe pipe"))
        self.bad("1 containers from before", after=lambda a: a["pods"][2]["containers"].__setitem__(1, ["containerd://oldsecond", 0]))   # not only the first of a pod
    def test_writer_that_stopped_by_itself(self):
        ended = "".join(f"kernel-swap: step {x}\n" for x in ("jump", "mark-done", "delete", "close-pipes", "discard", "delete"))
        dead = lambda w: w.update(stopped="EOFError: x", at=900.0, last=900.0)
        for step in ("seal", "open", "after"):
            with self.subTest(step): self.bad("the writer stopped by itself 100.0 s before the cut: EOFError", step, writer=dead, texts={"console-before.txt": "kernel-swap: step %s\n" % step if step != "after" else ended})
        for step in ("failed-seal", "killed-seal"):
            with self.subTest(step): self.good(step, writer=dead, texts={"console-before.txt": "kernel-swap: step seal\n"})
        sealed = dict(step="seal", texts={"console-before.txt": "kernel-swap: step seal\n"})
        self.good(**sealed, writer=lambda w: w.update(stopped="EOFError", at=1000.5))                # the cut itself broke its connection
        self.bad("stopped by itself", **sealed, writer=lambda w: w.update(stopped="EOFError", at=999.0))
        console = {"console-before.txt": ended}
        self.good("after", writer=lambda w: w.update(last=995.0), texts=console); self.bad("last commit was 5.1 s before the cut", "after", writer=lambda w: w.update(last=994.9), texts=console)
        self.good("seal", writer=lambda w: w.update(last=900.0), texts={"console-before.txt": "kernel-swap: step seal\n"})        # the pods sleep there
        self.bad("no writer.json", **sealed, drop="writer")
        old = dict(step="seal", marks=lambda m: m.pop("cpus"), drop="writer"); said = lambda t: {**sealed["texts"], "writer.txt": t}
        self.good(**old, texts=said("")); self.good(**old, texts=sealed["texts"]); self.bad("the writer stopped by itself", **old, texts=said("writer stopped at 30 EOFError\n"))
    def test_all_files_are_from_one_run(self):
        def new(**k):
            d = dict(marks=lambda m: m.update(cut=judge.SINCE + 1., start=judge.SINCE + 2., ready=judge.SINCE + 52., run="r1"), writer=lambda w: w.update(last=judge.SINCE + .9, at=judge.SINCE + .9, run="r1"), **{f: lambda x: x.update(run="r1") for f in ("before", "after", "left", "db")}); d.update(k); return d
        lines = "1.0 [ 2.0] kernel-swap: step seal\n"; numbers = lambda run: {"confirmed.json": json.dumps(dict(confirmed=100, run=run))}; ok = {"console-before.txt": "run r1\n" + lines, **numbers("r1")}; self.good("seal", texts=ok, **new())
        for f in ("confirmed", "db"): self.assertIn(f, GOOD)
        self.bad("confirmed is from run r2", "seal", texts={**ok, **numbers("r2")}, **new()); self.bad("confirmed is from run None", "seal", texts={**ok, "confirmed.json": "100"}, **new())
        self.bad("writer is from run r2", "seal", texts=ok, **new(writer=lambda w: w.update(last=judge.SINCE, at=judge.SINCE, run="r2"))); self.bad("writer is from run None", "seal", texts=ok, drop="writer", **new(writer=lambda w: None))
        for f in ("before", "after", "left", "db"): self.bad(f"{f} is from run r2", "seal", texts=ok, **new(**{f: lambda x: x.update(run="r2")})); self.bad(f"{f} is from run None", "seal", texts=ok, **new(**{f: lambda x: None}))
        self.bad("console is from run r2", "seal", texts={**ok, "console-before.txt": "run r2\n" + lines}, **new()); self.bad("console is from run None", "seal", texts={**ok, "console-before.txt": lines}, **new())
    def test_runs_from_before_the_database_files_had_a_number(self):
        f = lambda x: x.update(run="r1"); k = dict(before=f, after=f, left=f, marks=f); self.good("seal", texts={"console-before.txt": "run r1\nkernel-swap: step seal\n"}, **k); self.bad("left is from run r2", "seal", texts={"console-before.txt": "run r1\nkernel-swap: step seal\n"}, **{**k, "left": lambda x: x.update(run="r2")})
    def test_the_step_that_was_really_cut(self):
        console = lambda *steps: {"console-before.txt": "".join(f"1.0 [ 2.0] kernel-swap: step {x}\n" for x in steps)}
        swap = ("jump", "containers", "cgroups", "compare", "open", "delete", "delete")
        self.good("containers", texts=console("jump", "containers")); self.good("containers", texts=console(*swap[:3]))
        self.bad("the label says containers, but the swap had reached compare", "containers", texts=console(*swap[:4]))
        self.bad("the swap had reached delete", "containers", texts=console(*swap))
        self.bad("the swap had reached jump", "containers", texts=console("jump"))                  # it never began
        self.bad("reached jump", "containers", texts=console("containers", "cgroups", "compare", "jump"))   # only an earlier swap came that far
        whole = ("jump", "compare", "open", "mark-done", "delete", "record", "close-pipes", "discard", "delete"); self.good("after", texts=console(*whole))
        for name, steps in {"another cut": ("save",), "no end": whole[:-1], "cut at close-pipes": whole[:-2], "the next swap had begun": (*whole, "check"), "it was saving again": (*whole, "check", "hold", "save"), "no close-pipes": (*whole[:-3], *whole[-2:]), "not marked as done": tuple(x for x in whole if x != "mark-done"), "only the swap before came so far": (*whole, "jump", "compare"), "given up": (*whole[:2], "abort", *whole[2:]), "only the swap before was marked as done": (*whole, *(x for x in whole if x != "mark-done"))}.items():
            with self.subTest(name): self.bad("the label says after, but the swap did not end", "after", texts=console(*steps))
        self.bad("no console-before.txt", "containers")
        # a program that is killed prints nothing; what the tool does after CRIU was killed does not count
        for step in ("killed-containers", "failed-containers"):
            who = "criu" if step[0] == "f" else "kernel-swap"
            self.good(step, texts={"console-before.txt": console("early-hold", "containers")["console-before.txt"] + f"kill9: {who} killed at step containers\n" + console("abort", "end-work", "open")["console-before.txt"]})
        # the console can lose the line of a step. The one of the kill proves it began
        lost = lambda *steps: {"console-before.txt": console("mounts", "early-hold", *steps)["console-before.txt"] + "kill9: kernel-swap killed at step mounts\n"}
        self.good("killed-mounts", texts=lost("state", "flannel")); self.bad("reached network", "killed-mounts", texts=lost("state", "flannel", "binds", "network"))
        self.bad("reached flannel", "killed-mounts", texts=console("early-hold", "flannel")); self.bad("reached flannel", "mounts", texts=lost("flannel"))
        self.bad("reached wait-address", "killed-compare", texts={"console-before.txt": console("early-hold", "compare", "end-work", "wait-address")["console-before.txt"] + "kill9: kernel-swap killed at step compare\n"})
        with tempfile.TemporaryDirectory() as t:
            self.folder(t, texts=console(*swap)); r = subprocess.run([sys.executable, "-I", cutjudge.__file__, t, "r", "containers", "2", t + "/x.csv"], capture_output=True, text=True)
            with open(t + "/reached.txt") as h: self.assertEqual(h.read(), "delete\n")
            self.assertEqual(r.returncode, 1); self.assertIn("reached delete", r.stdout)
    def test_wrote(self):
        "the database is written to while the tool stands still with the images on disk"
        text = lambda *steps: {"console-before.txt": "".join(f"kernel-swap: step {x}\n" for x in steps)}
        k = dict(step="wrote-mark-done", texts=text("delete", "jump", "open", "nudge", "mark-done"), marks=lambda m: m.update(wrote=dict(paused=80, at_cut=100, images=12)))
        self.good(**k)
        with_ = lambda **w: dict(k, marks=lambda m: m.update(wrote=dict(dict(paused=80, at_cut=100, images=12), **w)))
        self.bad("only 19 commits confirmed after open, that proves nothing", **with_(paused=81))
        self.bad("were not noted", **with_(paused=None)); self.bad("were not noted", **dict(k, marks=lambda m: None)); self.bad("at the cut 99", **with_(at_cut=99))
        self.bad("no images seen on disk", **with_(images=0)); self.bad("no images seen on disk", **with_(images=None))
        self.bad("delete had begun", **dict(k, texts=text("jump", "open", "nudge", "mark-done", "delete")))
        self.bad("does not show open", **dict(k, texts=text("jump", "nudge", "mark-done"))); self.bad("does not show", **dict(k, texts=text("open", "mark-done", "jump")))
        self.bad("only nudge and mark-done", **dict(k, step="wrote-record", texts=text("jump", "open", "record")))
        self.bad("last commit was 6.0 s before", **k, writer=lambda w: w.update(last=994.0))
    def test_database_files_agree(self):
        self.bad("confirmed.json says 140, db.json 100", texts={"confirmed.json": "140"})
        for found in (99, 102):
            with self.subTest(found): self.bad(f"found {found}", db=lambda d: d.update(found=found))
        self.good(db=lambda d: d.update(found=100))
        self.bad("database: confirmed 100, but the table holds 40 rows", db=lambda d: d.update(found=40, result="confirmed 100, but the table holds 40 rows"))
    def test_odd_files_give_a_row(self):
        for name, text in (("before.json", "{}"), ("after.json", "null"), ("left.json", "[]"), ("marks.json", '{"cut": "x"}'), ("db.json", "7"), ("writer.json", "[1]")):
            with self.subTest(name, text=text): self.bad("cannot be judged", "after", texts={name: text})
        for text in ("", "{"): self.bad("no after", texts={"after.json": text})
        with tempfile.TemporaryDirectory() as t:
            self.folder(t, texts={"before.json": "{}"}); r = subprocess.run([sys.executable, "-I", cutjudge.__file__, t, "r", "seal", "0", t + "/x.csv"], capture_output=True, text=True); self.assertEqual(r.returncode, 1, r.stderr)
            with open(t + "/x.csv") as h: self.assertIn("r,seal,0,cannot be judged", h.read())
    def test_fuzz(self):
        odd = (None, True, -1, 0, 3.5, "", "x", "\ud800", [], [None], {}, {"x": 1})
        def spots(x, path=()):
            yield path
            for k, v in (x.items() if isinstance(x, dict) else enumerate(x) if isinstance(x, list) else ()): yield from spots(v, (*path, k))
        rnd = random.Random(7); good = dict(GOOD, marks=dict(GOOD["marks"], wrote=dict(paused=80, at_cut=100, images=1), stays=False)); all_spots = [p for p in spots(good) if p]
        with tempfile.TemporaryDirectory() as t:
            for n in range(1200):
                d = copy.deepcopy(good); path = rnd.choice(all_spots); x = d
                for k in path[:-1]: x = x[k]
                x[path[-1]] = rnd.choice(odd)
                for k, v in d.items():
                    with open(f"{t}/{k}.json", "w") as h: json.dump(v, h)
                step = rnd.choice((None, "seal", "wrote-mark-done", "after"))
                with open(f"{t}/console-before.txt", "wb") as h: h.write(rnd.choice((b"", b"\xff\x00", b"kernel-swap: step jump\nkernel-swap: step open\nkernel-swap: step seal\n")))
                try: cutjudge.judge(t, step)["result"].encode()
                except Exception as e: self.fail((n, step, path, repr(e)))
    def test_exit_code(self):
        for change, code in (({}, 0), (dict(db=lambda d: d.update(result="gone")), 1)):
            with tempfile.TemporaryDirectory() as t: self.assertEqual(subprocess.run([sys.executable, "-I", cutjudge.__file__, self.folder(t, **change, texts={"console-before.txt": "kernel-swap: step seal\n"}), "r", "seal", "0", t + "/x.csv"], capture_output=True).returncode, code)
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
