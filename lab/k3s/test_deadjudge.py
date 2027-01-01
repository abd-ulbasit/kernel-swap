# The judge of the dead disk: one good result is built here, then damaged in one place at a time.
import copy, json, os, subprocess, sys, tempfile, unittest
H = os.path.dirname(os.path.abspath(__file__)); sys.path.insert(0, H)
import deadjudge, judge
from test_judge import GOOD as G
T = judge.SINCE + 1000
LOG = ["5.10 step seal", "90.00 step check", "95.00 step save", "99.10 step seal", "229.00 step undo-load", "239.00 step undo-plan", "239.10 step undo-save", "238.00 step discard", "470.00 old words that are no step"]
def good():
    d = copy.deepcopy(G); d["after"].update(boot="b1", kernel=G["before"]["kernel"]); c = d["clients"]; c["start"] = T; c["seconds"] = 400
    for h in c["held"].values(): h["last_at"] = 395
    for n in c["new"].values(): n["changes"] = [[.2, True], [8.1, False], [150.0, True]]
    c["new"]["valkey"]["changes"][-1][0] = 153.0
    d["marks"] = dict(dead=T + 10, back=T + 190, ready=T + 250, k3s="activating", step="seal", what="dead"); d["timeouts"] = dict(before={"podinfo-5-a": 1, "traefik-6-b": 0, "svclb-traefik-7-c": 0}, after={"podinfo-5-a": 1, "traefik-6-b": 0, "svclb-traefik-7-c": 0}); d["guest"] = "the swap failed\n== log\n" + "\n".join(LOG) + "\n== check\nall good\n"; d["console"] = "1.0 [ 9.0] dead: the disk answers no more\n"
    return d
class Dead(unittest.TestCase):
    def go(self, drop=(), name="dead-seal-1", run="r1", **change):
        d = good()
        for k in ("before", "after", "clients", "marks", "left", "timeouts"): d[k]["run"] = run
        for k, f in change.items(): d[k] = f(d[k]) or d[k]
        with tempfile.TemporaryDirectory() as t:
            for k, v in d.items():
                if k in drop: continue
                with open(f"{t}/{k}" + (".txt" if isinstance(v, str) else ".json"), "w") as h: h.write(v) if isinstance(v, str) else json.dump(v, h)
            return deadjudge.judge(t, "new")
    def bad(self, word, **k): r = self.go(**k); self.assertIn(word, r["result"]); return r
    def test_good(self): self.assertEqual(self.go(), dict(version="new", step="seal", what="dead", result="ok", stood_s=143.0, dead_s=180.0, k3s_meanwhile="activating", next_swap="free", gave_up="", lost=""))
    def test_the_pods_waited_for_the_disk(self):
        def late(c): c["new"]["podinfo"]["changes"][-1][0] = 190.5
        self.assertEqual(self.bad("until the disk came back, 180.5 s", clients=late)["stood_s"], 180.5)
        self.bad("stood still until", clients=lambda c: c["new"]["podinfo"]["changes"][-1].__setitem__(0, 190.0))
    def test_too_long(self):
        slow = lambda s: dict(marks=lambda m: m.update(back=T + 300), clients=lambda c: c["new"]["podinfo"]["changes"][-1].__setitem__(0, 10 + s))
        self.assertEqual(self.go(**slow(180))["result"], "ok"); self.bad("stood still for 180.1 s", **slow(180.1))
    def test_never_again(self):
        self.assertIsNone(self.bad("refused to the end", clients=lambda c: c["new"]["memory"]["changes"].pop() and None)["stood_s"]); self.bad("refused to the end", clients=lambda c: c["new"].pop("memory") and None)
    def test_the_first_failure_comes_after_the_disk_died(self):
        self.assertEqual(self.go(clients=lambda c: c["new"]["valkey"]["changes"][1].__setitem__(0, 11.5))["stood_s"], 143.0)
    def test_the_disk_died_too_late(self):
        for changes in ([[.2, True]], [[.2, True], [8.1, False], [14.9, True]], [[.2, True], [5, False], [9, True]]):
            def all(c):
                for n in c["new"].values(): n["changes"] = changes
            with self.subTest(changes): self.bad("ended too late", clients=all)
        self.bad("never stopped", marks=lambda m: m.pop("dead") and None)
    def slow(self, steps=("seal", "jump"), stood=300.0, guest=None):
        def c(x):
            for n in x["new"].values(): n["changes"][-1][0] = 10 + stood
            x["seconds"] = 800
            for h in x["held"].values(): h["last_at"] = 795
        console = "kernel-swap: step jump\n" + "dead: the disk answers no more\n" + "".join(f"kernel-swap: step {s}\n" for s in steps)
        return dict(clients=c, marks=lambda m: m.update(what="slow", back=T + 290), console=lambda _: console, **({"guest": guest} if guest else {}))
    def test_a_slow_disk(self):
        self.assertEqual(self.go(**self.slow())["result"], "ok"); self.bad("taken for a dead one", **self.slow(steps=("seal",))); self.bad("taken for a dead one", **self.slow(guest=lambda g: "no answer from the disk\n" + g))
        late = "no answer from the disk of the log for 10s, and this goes on without it: 7.1 step jump\n"       # a line of the log that comes later is no reason to give up
        self.assertEqual(self.go(**self.slow(guest=lambda g: late + g))["result"], "ok"); self.bad("taken for a dead one", **self.slow(guest=lambda g: late + "seal the plan: no answer from the disk for 2m0s\n" + g))
        self.assertEqual(self.go(**self.slow(stood=180))["result"], "ok"); self.bad("shows nothing", **self.slow(stood=179.9))
    def test_a_slow_disk_may_cost_connections(self):
        "The bar for a slow disk asks whether the tool waits. The old version loses connections in such a pause too. So they are shown and not judged, but only there."
        s = self.slow(); base = s["clients"]; cut = lambda c: (base(c), c["held"]["postgres"].update(error="ConnectionResetError", last_at=8)) and None
        r = self.go(**{**s, "clients": cut}); self.assertEqual((r["result"], r["lost"]), ("ok", "postgres"))
        r = self.bad("postgres: the held connection", clients=lambda c: c["held"]["postgres"].update(error="ConnectionResetError", last_at=8)); self.assertEqual(r["lost"], "postgres")
        self.bad("not the same containers", **{**s, "clients": cut}, after=lambda a: a["pods"][0]["containers"][0].__setitem__(0, "containerd://new"))
    def test_the_pods_are_the_same(self):
        self.bad("another boot", after=lambda a: a.update(boot="b2")); self.bad("other firewall rules", after=lambda a: a["rules"].pop() and None); self.bad("not the expected pods", before=lambda b: b["pods"].pop() and None); self.bad("not the expected pods", before=lambda b: b["pods"][0].update(ready=False))
        self.bad("not the same containers", after=lambda a: a["pods"][0]["containers"][0].__setitem__(0, "containerd://new")); self.bad("coredns says", after=lambda a: a.update(dns="timeout"))
    def test_the_connections_went_on(self):
        for app in judge.HELD:
            for broken in (dict(error="timed out"), dict(holes=1), dict(ids=2), dict(last_at=219.9)):
                with self.subTest(app=app, **broken): self.bad(f"{app}: the held connection", clients=lambda c: c["held"][app].update(broken))
            self.bad(f"{app}: the held connection", clients=lambda c: c["held"].pop(app) and None)
        self.assertEqual(self.go(clients=lambda c: [h.update(last_at=220) for h in c["held"].values()] and None)["result"], "ok"); self.bad("checksum", clients=lambda c: c["held"]["memory"].update(crc=["crc-ok"]))
    def test_a_program_with_a_limit_of_its_own(self):
        "Go ends a connection after 150 s without any answer. That is no fault of the swap, but only if the kernel counted it in that pod."
        def cut(app, at=8.0, **more): return lambda c: c["held"][app].update(error="ConnectionResetError", error_at=160, last_at=at, **more)
        def count(pod, n=1): return lambda t: t["after"].update({pod: t["before"][pod] + n})
        for app, pod in (("podinfo", "podinfo-5-a"), ("push", "traefik-6-b")):
            with self.subTest(app):
                r = self.go(clients=cut(app), timeouts=count(pod)); self.assertEqual((r["result"], r["gave_up"]), ("ok", app)); broke = f"{app}: the held connection did not go on"
                for why, change in {"nothing was counted": dict(clients=cut(app)), "counted in another pod": dict(clients=cut(app), timeouts=count("svclb-traefik-7-c")), "the machine did not say": dict(clients=cut(app), timeouts=lambda t: t.update(after=None)), "fewer than before": dict(clients=cut(app), timeouts=count(pod, -1)),
                        "a pause of 134.9 s": dict(clients=cut(app, 15.1), timeouts=count(pod)), "it broke after the pause": dict(clients=cut(app, 200), timeouts=count(pod)), "no error, only silence": dict(clients=lambda c: c["held"][app].update(last_at=8.0), timeouts=count(pod)), "holes": dict(clients=cut(app, holes=1), timeouts=count(pod)), "another process": dict(clients=cut(app, ids=2), timeouts=count(pod))}.items():
                    with self.subTest(why): self.assertEqual(self.bad(broke, **change)["gave_up"], "")
                self.assertEqual(self.go(clients=cut(app, 15.0), timeouts=count(pod))["result"], "ok")
        self.bad("refused to the end", clients=lambda c: (cut("podinfo")(c), c["new"]["memory"]["changes"].pop()) and None, timeouts=count("podinfo-5-a"))
        for app in ("memory", "valkey", "postgres"): self.bad(f"{app}: the held connection", clients=cut(app), timeouts=lambda t: t["after"].update({k: 9 for k in t["after"]}))
        both = lambda c: (cut("podinfo")(c), cut("push")(c)) and None; self.assertEqual(self.go(clients=both, timeouts=lambda t: t["after"].update({"podinfo-5-a": 2, "traefik-6-b": 1}))["gave_up"], "podinfo push")
        self.bad("not the same containers", clients=cut("podinfo"), timeouts=count("podinfo-5-a"), after=lambda a: a["pods"][0]["containers"][0].__setitem__(0, "containerd://new"))
    def test_nothing_is_left(self):
        for k, v in dict(images=3, hold=1, paused=2, plan=["plan.json"]).items(): self.bad(f"left behind: {k}", left=lambda l: l.update({k: v}))
    def test_the_log(self):
        swapped = LOG[:4] + [LOG[5], LOG[4]] + LOG[6:]; text = lambda log: lambda _: "x\n== log\n" + "\n".join(log) + "\n== check\n"
        self.bad("log is not in order", guest=text(swapped)); self.bad("log is not in order", guest=text(LOG[:5])); self.bad("log is not in order", guest=text([])); self.assertEqual(self.go(guest=text(["99999.0 step check", *LOG]))["result"], "ok")
    def test_the_next_swap(self):
        jump = lambda m: m.update(step="jump"); no = lambda g: g + "an earlier swap met a disk that failed. Only a normal reboot is safe now\n"
        self.bad("would begin all the same", marks=jump); r = self.go(marks=jump, guest=no); self.assertEqual((r["result"], r["next_swap"]), ("ok", "refused")); self.bad("would begin all the same", marks=jump, guest=lambda g: "Only a normal reboot is safe now\n" + g)
    def test_files_of_one_run(self):
        self.bad("is from run r2", left=lambda l: l.update(run="r2")); self.bad("is from run None", run=None)
        for f in ("before", "after", "clients", "marks", "left", "timeouts"): self.bad(f"no {f}", drop=(f,))
        self.bad("cannot be judged", drop=("guest",))
    def test_the_words_of_a_series(self):
        with tempfile.TemporaryDirectory() as t:
            go = lambda *w: subprocess.run(["bash", f"{H}/series.sh", *w], env=dict(os.environ, OUT=t, DEAD="/bin/echo"), capture_output=True, text=True)
            self.assertEqual(go("dead:final-9f3f9d8:jump", "slow:final-9f3f9d8:seal").stdout, "final-9f3f9d8 jump dead\nfinal-9f3f9d8 seal slow\n")
            for words in (("dead:this:jump", "slow:final-9f3f9d8:seal"), ("plain", "dead:this:jump"), ("dead:this:jump", "swap")):      # the machine has one tool
                r = go(*words); self.assertEqual((r.returncode, r.stdout), (2, "")); self.assertIn("several versions", r.stderr)
            for word in ("dead:this:save", "slow:seal", "dead"): self.assertEqual(go(word).returncode, 2)
    def test_there_is_always_a_row(self):
        with tempfile.TemporaryDirectory() as t:
            for _ in range(2): self.assertEqual(subprocess.run([sys.executable, "-I", f"{H}/deadjudge.py", t, "new", t + "/dead.csv"], capture_output=True).returncode, 1)
            with open(t + "/dead.csv") as h: rows = h.read().splitlines()
            self.assertEqual((len(rows), rows[0]), (3, ",".join(deadjudge.COLS))); self.assertIn("no marks", rows[1])
if __name__ == "__main__": unittest.main()
