# Every kind of broken result must be called broken. One good result is built here, then damaged in one place at a time.
import copy, json, os, random, re, subprocess, sys, tempfile, unittest
sys.path.insert(0, os.path.dirname(os.path.abspath(__file__)))
import judge
PODS = "coredns local-path-provisioner memory metrics-server podinfo postgres svclb-traefik traefik valkey".split()
def pod(name, i): return dict(ns="x", name=f"{name}-{i}", uid=f"u{i}", phase="Running", ready=True, ip=f"10.42.0.{i}", containers=[[f"containerd://c{i}", 0]] + [[f"containerd://d{i}", 0]] * (name == "memory"))      # the memory pod has two
TASKS = [f"c{i}" for i in range(9)] + ["d2"]
def renew(a):
    "after a restart every container is new, and so the ones that run"
    for p in a["pods"]:
        for c in p["containers"]: c[0] = c[0].replace("//", "//n")
    a["output"] = [f"n{x} pipe pipe" for x in TASKS]
def held(): return dict(good=500, first=1, last=500, id="a", ids=1, holes=0, slow=[[8.0, 12.5]], error="", at=.1, last_at=140)
GOOD = dict(before=dict(kernel="7.2.11-300.fc45.x86_64", boot="b1", rules=["10.42.0.7 iptables-nft -A FORWARD -j DROP", "10.42.0.7 iptables-nft -A PREROUTING -j DNAT"], dns="10.43.0.1", web="404", cpus="0-3", output=[f"{x} pipe pipe" for x in TASKS], log=[1, 40, 40, 0], pods=[pod(n, i) for i, n in enumerate(PODS)]),
            after=dict(kernel="7.3.11-300.fc45.x86_64", boot="b2", rules=["10.42.0.7 iptables-nft -A FORWARD -j DROP", "10.42.0.7 iptables-nft -A PREROUTING -j DNAT"], dns="10.43.0.1", web="404", cpus="0-3", output=[f"{x} pipe pipe" for x in TASKS], log=[1, 100, 100, 0], pods=[pod(n, i) for i, n in enumerate(PODS)]),
            clients=dict(start=1000.0, seconds=140, held={"memory": dict(held(), crc=["crc-ok", "crc-ok"]), **{a: held() for a in ("podinfo", "valkey", "postgres", "push")}}, new={a: dict(failed_from="start", changes=[[.2, True], [8.1, False], [20.0, True]]) for a in ("memory", "podinfo", "valkey", "postgres")}),
            marks=dict(trigger=1008.0, ready=1025.0, to="7.3.11-300.fc45.x86_64", cpus="0-3", verify=dict(result="ok", changes=[])),
            left=dict(images=0, hold=0, criu_tables=0, paused=0, failed_units=[], plan=[], id="kernelswap.id=ab"))
class T(unittest.TestCase):
    def run_it(self, way="swap", drop=(), raw={}, name="x86_64-swap-1", new=False, **change):
        d = copy.deepcopy(GOOD)
        if new:       # a run of today: every file carries the number of the run
            d["clients"]["start"] += judge.SINCE; d["marks"]["trigger"] += judge.SINCE; d["marks"]["ready"] += judge.SINCE
            for f in d.values(): f["run"] = "r1"
        for k, f in change.items(): f(d[k])
        with tempfile.TemporaryDirectory() as t:
            t += "/" + name; os.mkdir(t)
            for k, v in d.items():
                if k not in drop:
                    with open(f"{t}/{k}.json", "w", encoding="latin1") as h: h.write(raw[k]) if k in raw else json.dump(v, h)
            return judge.judge(t, way)
    def bad(self, word, way="swap", **k):
        r = self.run_it(way, **k); self.assertNotEqual(r["result"], "ok", word); self.assertIn(word, r["result"])
    def test_good(self):
        r = self.run_it(); self.assertEqual((r["result"], r["pods_same"], r["held_same"], r["longest_wait_s"], r["outage_s"], r["ready_s"]), ("ok", 9, 5, 12.5, 11.9, 17.0))
    def failed(self, said=None, before="1", **k):
        "one pod could not be saved: all were awake again so soon that no client noticed"
        r = self.killed(**k); clients = r.pop("clients", None)
        def c(x):
            for h in x["held"].values(): h["slow"] = []
            for n in x["new"].values(): n["changes"] = [[.2, True]]
            clients and clients(x)
        said = dict(When="2", Outcome="failed before the jump: save: no") if said is None else said
        return dict(r, way="failed", clients=c, marks=lambda m: m.update(said=said, said_before=before))
    def test_killed_before_the_pods_slept(self):
        def awake(c):
            for h in c["held"].values(): h["slow"] = []
            for n in c["new"].values(): n["changes"] = [[.2, True]]
        marks = lambda n: lambda m: m.update(verify=dict(result="failed"), killed=n)
        self.assertEqual(self.run_it(**{**self.killed(clients=awake), "marks": marks(1)})["result"], "ok"); self.bad("no gap", **self.killed(clients=awake))      # an older run has no count
        for n in (0, 2, None):
            with self.subTest(n): self.bad(f"{n} programs were killed", **{**self.killed(), "marks": marks(n)})
        self.bad("0 programs were killed", **{**self.failed(), "marks": lambda m: m.update(said=dict(When="2", Outcome="failed before the jump: save: no"), said_before="1", killed=0)})
    def test_failed_save(self):
        r = self.run_it(**self.failed()); self.assertEqual((r["result"], r["pods_same"], r["held_same"], r["longest_wait_s"], r["outage_s"]), ("ok", 9, 5, "", ""))
        for said in ({}, dict(When="1", Outcome="failed before the jump: save: no"), dict(When="2", Outcome="ok"), dict(When="2", Outcome="failed before the jump: facts: no"), dict(When="2"), dict(Outcome="failed before the jump: save: no")):
            with self.subTest(said): self.bad("does not report", **self.failed(said=said))
        self.bad("does not report", **{**self.failed(), "marks": lambda m: None}); self.bad("another boot", **self.failed(after=lambda a: a.update(boot="b2"))); self.bad("left behind", **self.failed(left=lambda l: l.update(paused=1)))
        self.bad("pods unchanged 8", **self.failed(after=lambda a: a["pods"][3].update(uid="new"))); self.bad("no left", drop=("left",), **self.failed()); self.bad("not good", **self.failed(clients=lambda c: c["held"]["memory"].update(crc=["crc-ok", "CRC-BAD"])))
        for name, changes in (("never worked", [[.2, False]]), ("nothing seen", []), ("still down", [[.2, True], [9, False]]), ("down since long before", [[-9, True], [-5, False]])):
            with self.subTest(name): self.bad("valkey: new", **self.failed(clients=lambda c: c["new"]["valkey"].update(changes=changes)))
        self.assertEqual(self.run_it(**self.failed(clients=lambda c: c["new"]["valkey"].update(changes=[[.2, True], [9, False], [10.5, True]])))["outage_s"], 1.5)
        self.bad("slow 1 more", **self.failed(clients=lambda c: c["held"]["valkey"].update(slow=[[45, 1.5]])))
    def killed(self, after=None, **k):
        def a(x): x.update(boot="b1", kernel="7.2.11-300.fc45.x86_64"); after and after(x)
        return dict(way="killed", after=a, marks=lambda m: m.update(verify=dict(result="failed")), **k)
    def test_killed(self):
        r = self.run_it(**self.killed()); self.assertEqual((r["result"], r["pods_same"], r["held_same"], r["longest_wait_s"]), ("ok", 9, 5, 12.5))
        self.bad("another boot", **self.killed(after=lambda a: a.update(boot="b2")))
        self.bad("pods unchanged 8", **self.killed(after=lambda a: a["pods"][3].update(uid="new"))); self.bad("log lines", **self.killed(after=lambda a: a.update(log=[1, 100, 99, 0])))
        self.bad("held connections", **self.killed(clients=lambda c: c["held"]["valkey"].update(error="reset"))); self.bad("no gap", **self.killed(clients=lambda c: c["held"]["valkey"].update(slow=[])))
        self.bad("checksum", **self.killed(clients=lambda c: c["held"]["memory"].update(crc=["crc-ok", "crc-bad"])))
        for k, v in dict(images=3, hold=1, criu_tables=2, paused=1, failed_units=["k3s.service"], plan=["used"]).items():
            with self.subTest(k): self.bad("left behind: " + k, **self.killed(left=lambda l: l.update({k: v})))
        self.assertIn("no left", self.run_it(drop=("left",), **self.killed())["result"]); self.assertEqual(self.run_it(drop=("left",))["result"], "ok")
    def test_all_files_are_from_one_run(self):
        self.assertEqual(self.run_it(new=True)["result"], "ok"); marks = lambda v: dict(marks=lambda m: m.update(run=v))
        for f in ("before", "after", "clients", "left"):
            with self.subTest(f): self.bad(f"{f} is from run r2", new=True, **{f: lambda x: x.update(run="r2")}); self.bad(f"{f} is from run None", new=True, **{f: lambda x: x.pop("run")})
        self.bad("is from run r1, marks from None", new=True, **marks(None)); self.bad("marks from r2", new=True, **marks("r2"))
        nothing = {f: (lambda x: x.update(run="")) for f in ("before", "after", "clients", "left", "marks")}; self.bad("before is from run ", new=True, **nothing)
        self.bad("after is from run None", marks=lambda m: m.update(run="r1"))         # a number in an older run counts too
    def test_a_swap_of_today_cannot_lack_what_it_left_behind(self):
        "a script that forgets to ask would look like a run from before it was asked"
        self.assertEqual(self.run_it(new=True, drop=("left",))["result"], "no left"); self.assertEqual(self.run_it(drop=("left",))["result"], "ok")
        self.assertEqual(self.run_it("reboot", new=True, drop=("left",), after=renew)["result"].count("no left"), 0)
        self.bad("left behind: images", new=True, left=lambda l: l.update(images=3))
    def test_one_long_refusal_of_new_clients(self):
        def late(until):
            def c(c):
                for n in c["new"].values(): n["changes"] = [[.2, True], [8.1, False], [until, True]]
                c["seconds"] = 400
                for h in c["held"].values(): h["last_at"] = 400
            return c
        self.assertEqual(self.run_it(clients=late(98.1))["outage_s"], 90.0); self.assertEqual(self.run_it(clients=late(98.1))["result"], "ok")
        self.bad("new clients were refused for 90.1 s", clients=late(98.2)); self.bad("new clients were refused", **self.killed(clients=late(128)))
        self.assertEqual(self.run_it("reboot", after=renew, clients=late(128))["result"], "ok")                 # a reboot may take as long as it takes
    def test_a_short_failure_long_after_a_reboot(self):
        def again(c):
            for n in c["new"].values(): n["changes"] = [[.2, True], [8.1, False], [20.0, True], [60, False], [61.2, True]]
        r = self.run_it("reboot", after=renew, clients=again); self.assertEqual((r["result"], r["outage_s"]), ("ok", 11.9))       # the longest one, and not all the good time between them
        self.bad("valkey: new connections stopped 2 times", clients=again); self.assertEqual(self.run_it(clients=again)["outage_s"], 11.9)
    def test_a_busy_disk_was_busy(self):
        "a reboot on a quiet disk must not stand in the row of a busy one"
        busy = lambda **k: dict(marks=lambda m: m.update(writers={**dict(before="active", after="inactive"), **k}), new=True)
        for name, way, more in (("x86_64-busy-1", "swap", {}), ("x86_64-busy-reboot-1", "reboot", dict(after=renew)), ("x86_64-busy-kexec-1", "kexec", dict(after=renew))):
            with self.subTest(name):
                more = {**more, **({"after": lambda a: (renew(a), a.update(kernel="7.3.11-300.fc45.x86_64"))} if way == "kexec" else {})}
                self.assertEqual(self.run_it(way, name=name, **busy(), **more)["result"], "ok"); self.bad("the eight programs: inactive before, inactive after", way, name=name, **busy(before="inactive"), **more)
                self.bad("the eight programs: active before, active after", way, name=name, **busy(after="active"), **more); self.bad("the eight programs: None before, None after", way, name=name, new=True, **more)
        self.assertEqual(self.run_it(name="x86_64-busy-1")["result"], "ok"); self.bad("the eight programs: inactive", name="x86_64-busy-1", marks=lambda m: m.update(writers=dict(before="inactive", after="inactive")))         # an older run did not note it
    def test_how_long_an_outage_is(self): self.assertEqual(judge.outages([[1, True], [2, False], [3, False], [7, True], [8, False], [9, True], [10, False]]), [5, 1])
    def test_a_full_disk_after_the_save(self):
        said = lambda at: dict(When="2", Outcome=f"failed before the jump: {at}"); room = "seal: the disk of /var/lib/kernel-swap has 9 MB free, and the way back needs 258 MB"; seal = "x86_64-full-seal-1"
        self.assertEqual(self.run_it(name=seal, **self.failed(said=said(room)))["result"], "ok"); self.bad("does not report", name=seal, **self.failed(said=said("save: no space")))
        self.bad("does not report", name="x86_64-full-facts-1", **self.failed(said=said(room))); self.bad("does not report", name=seal, **self.failed(said=said("seal: cannot write"))); self.bad("does not report", name=seal, **self.failed(said=dict(When="2", Outcome="ok")))
    def test_missing_file(self):
        for f in ("before", "after", "clients", "marks"):
            with self.subTest(f): self.assertIn("no " + f, self.run_it(drop=(f,))["result"])
    def test_same_kernel(self): self.bad("kernel", after=lambda a: a.update(kernel="7.2.11-300.fc45.x86_64"))
    def test_same_kernel_even_if_wanted(self): self.bad("same kernel", after=lambda a: a.update(kernel="7.2.11-300.fc45.x86_64"), marks=lambda m: m.update(to="7.2.11-300.fc45.x86_64"))
    def test_no_new_boot(self): self.bad("boot", after=lambda a: a.update(boot="b1"))
    def test_lost_cpus(self): self.bad("cpus", after=lambda a: a.update(cpus="0"))
    def test_missing_pod_before(self): self.bad("expected", before=lambda b: b["pods"].pop(), after=lambda b: b["pods"].pop())
    def test_lost_pod(self): self.bad("pods unchanged 8 of 9, now 8", after=lambda a: a["pods"].pop(3))
    def test_pod_with_other(self):
        for name, f in dict(uid=lambda p: p.update(uid="z"), ip=lambda p: p.update(ip="1.1.1.1"), container=lambda p: p["containers"][0].__setitem__(0, "z"), restart=lambda p: p["containers"][0].__setitem__(1, 1), notready=lambda p: p.update(ready=False)).items():
            with self.subTest(name): self.bad("pods", after=lambda a: f(a["pods"][2]))
    def test_extra_pod(self): self.bad("pods unchanged 9 of 9, now 10", after=lambda a: a["pods"].append(pod("podinfo", 99)))
    def test_connection(self):
        for name, c in dict(cut=dict(error="EOFError"), hole=dict(holes=1), other_process=dict(ids=2), stopped_early=dict(last_at=30), few=dict(good=3), never=dict(good=0, slow=[], first=None)).items():
            with self.subTest(name): self.bad("held", clients=lambda x: x["held"]["valkey"].update(c))
    # Each test below was added because a broken judge slipped through without it (lab/mutate_judge.py).
    def test_unready_before(self): self.bad("before", before=lambda b: b["pods"][3].update(ready=False), after=lambda a: a["pods"][3].update(ready=False))
    def test_namespace(self): self.bad("pods unchanged 8", after=lambda a: a["pods"][2].update(ns="other"))
    def test_slow_at_another_time(self):
        for at in (2.0, 45.0):                                                  # long before the swap, long after it: neither is the gap of the swap
            with self.subTest(at): self.bad("no gap", clients=lambda c: c["held"]["valkey"].update(slow=[[at, 3.0]]))
    def test_second_gap_right_after(self): self.bad("slow 1 more", clients=lambda c: c["held"]["valkey"].update(slow=[[8.0, 12.5], [22.0, 3.0]]))
    def test_no_time_from_an_old_client(self):
        r = self.run_it(clients=lambda c: [x.pop("failed_from") for x in c["new"].values()]); self.assertEqual((r["result"], r["outage_s"]), ("ok", ""))
    def test_never_away(self): self.bad("new connections", clients=lambda c: c["new"]["podinfo"].update(changes=[[.2, True]]))
    def test_up_before_down(self): self.bad("new connections", clients=lambda c: c["new"]["podinfo"].update(changes=[[8.1, True], [9.0, False], [20.0, True]]))
    def test_longest_wait_wins(self): self.assertEqual(self.run_it(clients=lambda c: c["held"]["valkey"].update(slow=[[8.0, 14.5]]))["longest_wait_s"], 14.5)
    def test_kind(self): self.assertEqual([judge.kind(n) for n in ("svclb-traefik-x-1", "traefik-1", "other")], ["svclb-traefik", "traefik", "other"])
    def test_exit_code(self):
        import subprocess
        for f, code in ((lambda d: None, 0), (lambda d: d["after"].update(cpus="0"), 1)):
            d = copy.deepcopy(GOOD); f(d)
            with tempfile.TemporaryDirectory() as t:
                for k, v in d.items():
                    with open(f"{t}/{k}.json", "w") as h: json.dump(v, h)
                r = subprocess.run([sys.executable, "-I", judge.__file__, t, "r1", "swap", t + "/x.csv"], capture_output=True, text=True); self.assertEqual(r.returncode, code, r.stdout + r.stderr)
    # From the second review: each of these was called good.
    def test_wrong_new_kernel(self): self.bad("wanted 7.3.11", after=lambda a: a.update(kernel="7.3.10-300.fc45.x86_64"))
    def test_one_cpu_all_along(self): self.bad("cpus 0 before", before=lambda b: b.update(cpus="0"), after=lambda a: a.update(cpus="0")); self.bad("cpus 0-1 after", after=lambda a: a.update(cpus="0-1"))
    def test_client_waits_too_long(self): self.bad("waited 90.5", clients=lambda c: (c["held"]["valkey"].update(slow=[[8.0, 90.5]]))); self.assertEqual(self.run_it(clients=lambda c: c["held"]["valkey"].update(slow=[[8.0, 90.0]]))["result"], "ok")
    def test_rules_inside_pods(self):
        self.bad("2 became 1", after=lambda a: a["rules"].pop()); self.bad("or changed", after=lambda a: a["rules"].__setitem__(0, "x")); self.bad("no firewall rules", before=lambda b: b.update(rules=[]), after=lambda a: a.update(rules=[]))
        self.bad("after: no firewall rules", "kexec", after=lambda a: a.update(rules=[]))
    def test_output(self):
        for when in ("before", "after"):
            with self.subTest(when): self.bad(when + ": output", **{when: lambda f: f["output"].__setitem__(3, "c3 pipe /dev/null")}); self.bad(when + ": output", **{when: lambda f: f["output"].pop()})
        self.bad("after: output", "kexec", after=lambda f: f["output"].__setitem__(3, "c3 /dev/null pipe"))
    def test_log_goes_on(self):
        for log in ([1, 99, 99, 0], [1, 101, 100, 0], [2, 101, 100, 0], [2, 101, 101, 0], [0, 0, 0, 0], [1, 40, 40, 0]):
            with self.subTest(log): self.bad("log lines", after=lambda f: f.update(log=log))
    def test_dns_and_web(self):
        for k in ("before", "after"):
            with self.subTest(k): self.bad(k + ": coredns", **{k: lambda f: f.update(dns="TimeoutError")}); self.bad("traefik 000", **{k: lambda f: f.update(web="000")}); self.bad("traefik 502", **{k: lambda f: f.update(web="502")})
    def test_tool_must_agree(self): self.bad("the tool itself says", marks=lambda m: m.update(verify=dict(result="1 change"))); self.bad("the tool itself says", marks=lambda m: m.update(verify={}))
    def test_limits_of_a_held_connection(self):
        self.bad("held", clients=lambda c: c["held"]["valkey"].update(good=50, last=50)); self.bad("held", clients=lambda c: c["held"]["valkey"].update(last_at=135)); self.assertEqual(self.run_it(clients=lambda c: c["held"]["valkey"].update(good=51, last=51, last_at=135.1))["result"], "ok")
    def test_a_stalled_client_is_a_hint_and_no_excuse(self):
        slow = lambda c: (c["held"]["valkey"]["slow"].append([45, 1.5]), c.update(stalls=[[45, 1.5]]))
        self.bad("valkey: slow 1 more times; the client's own computer stood still 1 times", clients=slow)
        self.assertEqual(self.run_it(clients=lambda c: c.update(stalls=[[45, .6]]))["result"], "ok")
    def test_gap_limit(self): self.bad("no gap", clients=lambda c: c["held"]["valkey"].update(slow=[[25.0, 3.0]])); self.assertEqual(self.run_it(clients=lambda c: c["held"]["valkey"].update(slow=[[24.9, 3.0]]))["result"], "ok")
    def test_memory_checksum(self):
        for c in (["crc-ok", "CRC-BAD"], ["CRC-BAD", "crc-ok"], ["crc-ok"], []):
            with self.subTest(c): self.bad("memory", clients=lambda x: x["held"]["memory"].update(crc=c))
        self.bad("not good", clients=lambda x: x["held"]["memory"].update(crc=["crc-ok", "CRC-BAD"])); self.bad("not good", clients=lambda x: x["held"]["memory"].update(crc=["CRC-BAD"]))
        self.bad("not read", clients=lambda x: x["held"]["memory"].pop("crc")); self.bad("not read", clients=lambda x: x["held"]["memory"].update(crc=["crc-ok"]))
    def test_missing_app(self): self.bad("held", clients=lambda x: x["held"].pop("postgres")); self.bad("held", clients=lambda x: x["held"].pop("push"))
    def test_slow_again_after_the_swap(self): self.bad("slow", clients=lambda x: x["held"]["podinfo"]["slow"].append([40.0, 4.9]))
    def test_no_gap_means_no_jump_was_seen(self): self.bad("gap", clients=lambda x: x["held"]["podinfo"].update(slow=[]))
    def test_gap_before_the_trigger(self): self.bad("slow", clients=lambda x: x["held"]["podinfo"]["slow"].insert(0, [2.0, 3.0]))
    def test_new_connections_never_back(self): self.bad("new", clients=lambda x: x["new"]["podinfo"]["changes"].pop())
    def test_new_connections_flap(self):
        self.bad("podinfo: new connections stopped 2 times", clients=lambda x: x["new"]["podinfo"]["changes"].extend([[60.0, False], [63.0, True]]))
    def test_reboot_needs_no_same_pods_but_all_ready(self):
        cut = lambda x: [h.update(error="EOFError") for h in x["held"].values()]; new = renew
        r = self.run_it("reboot", clients=cut, after=new); self.assertEqual((r["result"], r["pods_same"], r["held_same"], r["longest_wait_s"]), ("ok", 0, 0, ""))
        lost = lambda c: (cut(c), c["held"]["memory"].update(crc=["crc-ok"])); self.assertEqual(self.run_it("reboot", clients=lost, after=new)["result"], "ok")   # memory is lost in a reboot, that is no fault
        self.bad("stale", "reboot", clients=cut)   # after a reboot the API repeats the old status for a while
        self.bad("pods not all ready", "reboot", clients=cut, after=lambda a: (new(a), a["pods"][0].update(ready=False))); self.bad("pods not all ready", "reboot", clients=cut, after=lambda a: (new(a), a["pods"].pop()))
        self.assertEqual(self.run_it("reboot", clients=cut, after=lambda a: (new(a), a.update(kernel=GOOD["before"]["kernel"])))["result"], "ok"); self.bad("boot", "reboot", clients=cut, after=lambda a: (new(a), a.update(boot="b1")))
    def test_unknown_way(self):
        with self.assertRaises(SystemExit): self.run_it("magic")

    # From the third review: each of these was called good, or ended without a row.
    def test_old_container_runs_beside_the_new(self):
        self.bad("after: output", after=lambda a: a["output"].append("old pipe pipe"))
        self.bad("after: output", after=lambda a: a["output"].__setitem__(3, "old pipe pipe"))       # the right number, but not the pods'
        self.bad("before: output", before=lambda a: a["output"].__setitem__(9, "c0 pipe pipe"))
    def test_client_watched_long_enough(self):
        short = lambda n: lambda c: (c.update(seconds=n), [h.update(last_at=n) for h in c["held"].values()])
        self.bad("watched only 114.9 s", clients=short(139.9)); self.assertEqual(self.run_it(clients=short(140.0))["result"], "ok")
        for way in (self.killed, self.failed):
            k = way(); c = k.pop("clients", lambda x: None); self.bad("watched only", **k, clients=lambda x: (c(x), short(100)(x)))
        cut = lambda x: (short(40)(x), [h.update(error="EOFError") for h in x["held"].values()])
        self.assertEqual(self.run_it("reboot", clients=cut, after=renew)["result"], "ok")               # a baseline may be watched for less
    def test_swap_leaves_nothing(self):
        for k, v in dict(images=9, hold=1, criu_tables=3, paused=2, failed_units=["k3s.service"], plan=["used"]).items():
            with self.subTest(k): self.bad("left behind: " + k, left=lambda l: l.update({k: v}))
        self.assertEqual(self.run_it(drop=("left",))["result"], "ok")                                   # runs from before it was looked at
        self.bad("no left", left=lambda l: None, raw=dict(left=""))
        cut = lambda x: [h.update(error="EOFError") for h in x["held"].values()]
        self.assertEqual(self.run_it("reboot", clients=cut, after=renew, left=lambda l: l.update(images=1))["result"], "ok")      # run.sh looks only where pods live on
    def test_second_outage_and_slow_start(self):
        flap = lambda c: c["new"]["valkey"].update(changes=[[.2, True], [9, False], [10.5, True], [60, False], [140, True]])
        self.bad("valkey: new connections stopped 2 times", clients=flap); self.bad("valkey: new connections stopped 2 times", **self.failed(clients=flap))
        late = lambda n: dict(marks=lambda m: m.update(ready=m["trigger"] + n), clients=lambda c: (c.update(seconds=900), [h.update(last_at=900) for h in c["held"].values()]))
        self.assertEqual(self.run_it(**late(600))["result"], "ok"); self.bad("ready only after 600.1 s", **late(600.1))
    def test_log_lines_out_of_order(self):
        self.bad("1 log lines out of order after", after=lambda a: a.update(log=[1, 100, 100, 1]))
        self.bad("2 log lines out of order before", before=lambda a: a.update(log=[1, 40, 40, 2]))
        self.assertEqual(self.run_it(before=lambda a: a.update(log=[1, 40, 40]), after=lambda a: a.update(log=[1, 100, 100]))["result"], "ok")
    def test_awk_of_facts(self):
        with open(os.path.join(os.path.dirname(judge.__file__), "facts.sh")) as h: awk = re.search(r"awk '(/\^line [^']*)'", h.read())[1]
        for lines, want in (("1 2 3 4", [1, 4, 4, 0]), ("1 2 3 3 5", [1, 5, 5, 2]), ("1 3 2 4", [1, 4, 4, 3]), ("5 6", [5, 6, 2, 0]), ("", [0, 0, 0, 0])):
            with self.subTest(lines): self.assertEqual(json.loads(subprocess.run(["awk", awk], input="".join(f"line {n}\n" for n in lines.split()) + "noise\n", capture_output=True, text=True, check=True).stdout), want)
    def test_attempt_that_was_running_at_the_command(self):
        running = lambda at: lambda c: c["new"]["valkey"].update(changes=[[.2, True], [at, False], [20.0, True]])
        r = self.run_it(clients=running(7.95)); self.assertEqual((r["result"], r["outage_s"]), ("ok", 12.1))
        self.assertEqual(self.run_it(clients=running(-1.9))["result"], "ok")
        self.bad("valkey: new connections", clients=running(-2.1))                                  # more than 10 s before: it failed by itself
        self.bad("valkey: new connections", clients=lambda c: c["new"]["valkey"].update(changes=[[1.0, False], [7.0, True]]))       # over before the command
    def test_files_that_contradict_each_other(self):
        self.bad("held", clients=lambda c: c["held"]["valkey"].update(last=1000)); self.bad("held", clients=lambda c: c["held"]["valkey"].update(good=100))
        self.bad("push stream", clients=lambda c: c["held"]["push"].update(id="77@other"))
    def test_odd_files_give_a_row(self):
        for k, v in (("before", "{}"), ("after", "null"), ("after", "[1]"), ("clients", '{"start": "x"}'), ("marks", "7")):
            with self.subTest(k=k, v=v): self.bad("cannot be judged", raw={k: v})
        for v in ("", "{", b"\xff".decode("latin1")):
            with self.subTest(v): self.bad("no after", raw=dict(after=v))
    def test_fuzz(self):
        "Whatever is in the files, there is a row and no exception."
        odd = (None, True, -1, 0, 3.5, 1e308, "", "x", "\ud800", [], [None], ["x", 1], {}, {"x": 1})
        def spots(x, path=()):
            yield path
            for k, v in (x.items() if isinstance(x, dict) else enumerate(x) if isinstance(x, list) else ()): yield from spots(v, (*path, k))
        rnd = random.Random(7); all_spots = [p for p in spots(GOOD) if p]
        with tempfile.TemporaryDirectory() as t:
            for n in range(1200):
                d = copy.deepcopy(GOOD); path = rnd.choice(all_spots); x = d
                for k in path[:-1]: x = x[k]
                if len(path) > 1 and rnd.random() < .2: del x[path[-1]]
                else: x[path[-1]] = rnd.choice(odd)
                for k, v in d.items():
                    with open(f"{t}/{k}.json", "w") as h: json.dump(v, h)
                way = rnd.choice(("swap", "killed", "failed", "reboot", "kexec"))
                try: r = judge.judge(t, way); r["result"].encode(); str(r).encode()
                except Exception as e: self.fail((n, way, path, x if len(path) == 1 else x, repr(e)))
    def test_a_row_even_for_odd_files(self):
        with tempfile.TemporaryDirectory() as t:
            for k in GOOD:
                with open(f"{t}/{k}.json", "w") as h: h.write("{}")
            r = subprocess.run([sys.executable, "-I", judge.__file__, t, "r1", "swap", t + "/x.csv"], capture_output=True, text=True); self.assertEqual(r.returncode, 1, r.stderr)
            with open(t + "/x.csv") as h: self.assertIn("r1,swap,cannot be judged", h.read())
    # From mutants that lived.
    def test_rules_of_a_killed_run(self): self.bad("firewall rules", **self.killed(after=lambda a: a["rules"].__setitem__(0, "x")))
    def test_kexec_is_checked_too(self):
        cut = lambda x: [h.update(error="EOFError") for h in x["held"].values()]
        new = lambda f: lambda a: (renew(a), f(a))
        self.assertEqual(self.run_it("kexec", clients=cut, after=new(lambda a: None))["result"], "ok")
        for word, f in (("same kernel", lambda a: a.update(kernel=GOOD["before"]["kernel"])), ("wanted", lambda a: a.update(kernel="7.3.10-1")), ("cpus 0 after", lambda a: a.update(cpus="0")), ("after: coredns", lambda a: a.update(dns="TimeoutError"))):
            with self.subTest(word): self.bad(word, "kexec", clients=cut, after=new(f))
    def test_swap_with_no_count_still_needs_a_gap(self): self.bad("no gap", clients=lambda c: [h.update(slow=[]) for h in c["held"].values()], marks=lambda m: m.update(killed=None))
if __name__ == "__main__": unittest.main()
