# Does a table show every run, also a bad one, and does the check see a number that somebody changed by hand?
import csv, importlib.util, json, os, tempfile, unittest
H = os.path.dirname(os.path.abspath(__file__)); spec = importlib.util.spec_from_file_location("table", os.path.join(H, "table.py")); table = importlib.util.module_from_spec(spec); spec.loader.exec_module(table)
K3S = "run way result kernels cpus pods_same held_same longest_wait_s outage_s ready_s".split()
class Test(unittest.TestCase):
    def setUp(self):
        t = tempfile.TemporaryDirectory(); self.addCleanup(t.cleanup); self.addCleanup(setattr, table, "R", table.R); table.R = t.name
        self.write("k3s.csv", K3S, ["x86_64-swap-1 swap ok a>b 0-3 9 5 3 2 21", "x86_64-swap-2 swap ok a>b 0-3 9 5 4  23.44", "x86_64-swap-3 swap lost|pod a>b 0-3 8 5 99 99 99", "x86_64-kill-save-1-1 killed ok a>a 0-3 9 5 1 1 7", "x86_64-reboot-1 reboot ok a>a 0-3 0 0   88", "aarch64-busy-1 swap ok a>b 0-3 9 5 1 1 9"])
        self.write("cuts.csv", "run step delay_s result kernels commits ready_s".split(), ["x-seal-0-1 seal 0 ok a>a 30 9", "x-seal-0-2 seal 0 ok a>a 20 8", "x-seal-0-3 seal 0 rows_lost a>a 5 7", "x-killed-mounts-0-1 killed-mounts 0 ok a>a 6 7"])
    def raw(self, run, began, ended, at):
        "what table.py reads of a run: the boot it began in, the boot it ended in, and when"
        d = os.path.join(table.R, "raw-k3s", run); os.makedirs(d)
        for name, v in dict(before=dict(boot=began), after=dict(boot=ended), marks=dict(trigger=at)).items():
            with open(f"{d}/{name}.json", "w") as h: json.dump(v, h)
    def write(self, name, columns, rows, version=None):
        with open(os.path.join(table.R, name), "w", newline="") as h: w = csv.writer(h); w.writerow([*columns, "version"]); w.writerows([*r.split(" "), version or table.VERSION] for r in rows)
    def test_versions_do_not_mix_and_no_run_disappears(self):
        rows = ["x86_64-reboot-1 reboot ok a>a 0-3 0 0   88", "x86_64-reboot-2 reboot ok a>a 0-3 0 0   44"]; self.write("k3s.csv", K3S, rows[:1], "older"); self.assertIn("| 1 of 1 | 0 of 9 | 0 of 5 |  |  | 88.0 |", table.k3s_earlier())
        self.assertEqual(len(table.k3s().splitlines()), 2); self.assertEqual(len(table.short().splitlines()), 2)
        with open(os.path.join(table.R, "k3s.csv"), "a", newline="") as h: csv.writer(h).writerow([*rows[1].split(" "), table.VERSION])
        for text, has, hasnt in ((table.k3s(), "44.0", "88.0"), (table.short(), "44.0", "88.0"), (table.k3s_earlier(), "88.0", "44.0")): self.assertIn(has, text); self.assertNotIn(hasnt, text); self.assertIn("1 of 1", text)
        self.write("cuts.csv", "run step delay_s result kernels commits ready_s".split(), ["x-seal-0-1 seal 0 ok a>a 30 9"], "older"); self.assertEqual(len(table.cuts().splitlines()), 2); self.assertIn("1 of 1", table.cuts_earlier())
    def test_two_older_versions_and_two_processors_are_rows_of_their_own(self):
        with open(os.path.join(table.R, "k3s.csv"), "w", newline="") as h: w = csv.writer(h); w.writerow([*K3S, "version"]); w.writerows([*r.split(" "), v] for v, r in (("old", "x86_64-swap-1 swap ok a>b 0-3 9 5 3 2 21"), ("new", "x86_64-swap-2 swap bad a>b 0-3 9 5 3 2 99"), ("new", "aarch64-swap-1 swap ok a>b 0-3 9 5 3 2 44")))
        text = table.k3s_earlier(); self.assertIn("| `old` | x86_64 | **swap** | 1 of 1 |", text); self.assertIn("| `new` | x86_64 | **swap** | 0 of 1 |", text); self.assertIn("| `new` | aarch64 | **swap** | 1 of 1 |", text); self.assertEqual([l.count("|") for l in text.splitlines()], [10] * 5); self.assertNotIn("Version", table.k3s())
        with open(os.path.join(table.R, "cuts.csv"), "w", newline="") as h: w = csv.writer(h); w.writerow("run step delay_s result kernels commits ready_s version".split()); w.writerows([*r.split(" "), v] for v, r in (("old", "x86_64-seal-0-1 seal 0 ok a>a 30 9"), ("old", "aarch64-seal-0-1 seal 0 ok a>a 30 88"), ("new", "aarch64-seal-0-2 seal 0 ok a>a 30 77"), (table.VERSION, "aarch64-seal-0-3 seal 0 ok a>a 30 66"), (table.VERSION, "x86_64-seal-0-4 seal 0 ok a>a 30 55")))
        self.assertEqual(table.cuts_earlier().splitlines()[2:], ["| `old` | x86_64 | `seal` | 0 | 1 of 1 | 30 | 9.0 |", "| `old` | aarch64 | `seal` | 0 | 1 of 1 | 30 | 88.0 |", "| `new` | aarch64 | `seal` | 0 | 1 of 1 | 30 | 77.0 |"]); self.assertEqual(table.cuts().splitlines()[2:], ["| x86_64 | `seal` | 0 | 1 of 1 | 30 | 55.0 |", "| aarch64 | `seal` | 0 | 1 of 1 | 30 | 66.0 |"])
    def test_every_run_counts_and_only_good_ones_give_numbers(self):
        lines = table.k3s().splitlines()[2:]; self.assertEqual([l.split(" | ")[1] for l in lines], [table.WAYS[w] for w in ("reboot", "swap", "kill", "busy")])
        self.assertEqual(lines[1], "| x86_64 | **swap** | 2 of 3 | 9 of 9 | 5 of 5 | 2.0 (1 runs); bad: 99.0 | 3.0 to 4.0 | 21.0 to 23.4 |"); self.assertIn("| 0 of 9 | 0 of 5 |  |  | 88.0 |", lines[0])
        self.assertEqual(table.cuts().splitlines()[2:], ["| x | `seal` | 0 | 2 of 3 | 20 to 30 | 8.0 to 9.0 |", "| x | none: `kill -9` of the tool at `mounts` | 0 | 1 of 1 | 6 | 7.0 |"])
    def test_the_repaired_version_has_tables_of_its_own(self):
        cut = "run step delay_s result kernels commits ready_s".split()
        for name, columns, row in (("k3s.csv", K3S, "x86_64-swap-{0} swap ok a>b 0-3 9 5 3 {1} 21"), ("cuts.csv", cut, "x86_64-seal-0-{0} seal 0 ok a>a {1} 9")):
            with open(os.path.join(table.R, name), "w", newline="") as h:
                w = csv.writer(h); w.writerow([*columns, "version"]); w.writerows([*row.format(i, n).split(" "), v] for i, n, v in ((1, 11, table.VERSION), (2, 22, table.REPAIRED), (3, 33, "old")))
        for text, mine, others in ((table.k3s(), "11", "22 33"), (table.k3s_repaired(), "22", "11 33"), (table.k3s_earlier(), "33", "11 22"), (table.cuts(), "11", "22 33"), (table.cuts_repaired(), "22", "11 33"), (table.cuts_earlier(), "33", "11 22")):
            with self.subTest(mine): self.assertIn(mine, text); self.assertIn("1 of 1", text); self.assertEqual(len(text.splitlines()), 3); [self.assertNotIn(o, text) for o in others.split()]
        self.assertNotIn("`" + table.REPAIRED, table.k3s_repaired()); self.assertEqual(table.times("swap"), [11.0])
    def test_the_cuts_after_prepare(self):
        columns = "machine version n kind result first prepare_ms after_ms silent lab".split(" ")
        rows = ["m1,old,1,later,lost 6 of 19,,9,8001,,whole", "m1,old,2,now,whole,,9,2,,whole", "m2,this,1,now,whole,,9,2,,whole", "m2,this,2,again,no answer,1,9,2,,", "m3,this,1,again,whole,1,9,3,once,whole"]
        with open(os.path.join(table.R, "prepare-cut.csv"), "w") as h: h.write(",".join(columns) + "\n" + "\n".join(rows) + "\n")
        self.assertEqual(table.prepare_cut().splitlines()[2:], ["| old | 8 s after `prepare` | 1 of 1 |  |", "| old | at once |  | 0 of 1 |", "| repaired | at once | 0 of 1 |  |", "| repaired | at once, after a second `prepare` | 0 of 1, 1 silent at first | 0 of 1, 1 without an answer |"])
    def test_the_dead_disk(self):
        with open(os.path.join(table.R, "dead.csv"), "w") as h: h.write("run,version,step,what,result,stood_s,dead_s,k3s_meanwhile,next_swap,gave_up,lost\n" + "\n".join(["a,final-9f3f9d8,seal,dead,stood still,390.5,361.0,inactive,free,,memory podinfo", "b,this,seal,dead,ok,141.0,175.0,activating,free,podinfo push,", "c,this,seal,dead,ok,139.2,172.0,activating,free,,", "d,this,seal,slow,ok,290.0,280.0,,free,podinfo,postgres", "e,this,,,no marks,,,,,,"]) + "\n")
        self.assertEqual(table.dead().splitlines()[2:], ["| old | stops answering at `seal` | 0 of 1 | 390.5 | 361.0 | 0 | 2 in 1 run |", "| repaired | stops answering at `seal` | 2 of 2 | 139.2 to 141.0 | 172.0 to 175.0 | 2 in 1 run | 0 |", "| repaired | answers every 90 s, at `seal` | 1 of 1 | 290.0 | 280.0 | 1 in 1 run | 1 in 1 run |", "| repaired | never began | 0 of 1 |  |  | 0 | 0 |"])
    def test_no_kind_of_run_is_left_out(self):
        self.write("k3s.csv", K3S, ["aarch64-full-save-1 failed ok a>a 0-3 9 5 1 1 9"]); self.assertIn("the disk is full", table.k3s())
        self.write("k3s.csv", K3S, ["aarch64-new-1 swap ok a>b 0-3 9 5 1 1 9"]); self.assertRaises(SystemExit, table.k3s)
        self.write("cuts.csv", "run step delay_s result kernels commits ready_s".split(), ["x-wrote-nudge-12-1 wrote-nudge 12 ok a>a 30 9"]); self.assertIn("| `nudge`, after the database wrote on for a while | 12 |", table.cuts())
    def test_ways_under_load_are_rows_of_their_own(self):
        self.write("k3s.csv", K3S, ["x86_64-busy-1 swap ok a>b 0-3 9 5 1 11 9", "x86_64-busy-reboot-1 reboot ok a>a 0-3 0 0  22 9", "x86_64-busy-kexec-1 kexec ok a>b 0-3 0 0  33 9", "x86_64-reboot-1 reboot ok a>a 0-3 0 0  44 9"])
        for text in (table.k3s(), table.short()): self.assertEqual([(l.split(" | ")[1], l.split(" | ")[5]) for l in text.splitlines()[2:]], [(table.WAYS[w], n) for w, n in (("reboot", "44.0"), ("busy-reboot", "22.0"), ("busy-kexec", "33.0"), ("busy", "11.0"))])
    def test_the_word_follows_the_rule(self):
        "docs/FINAL-SERIES.md: the slowest swap against the quickest reboot, good or bad, and a run that never came back is slower than all"
        inf = float("inf")
        for swaps, others, n, word in (([10, 20], [30, 21], 2, "quicker"), ([10, 21], [21, 30], 1, "not quicker"), ([10, 11, 30], [20, 25], 2, "often quicker"), ([10, 11, inf], [20], 2, "often quicker"), ([10, 30], [20], 1, "not quicker"), ([30], [20], 0, "not quicker"), ([10], [inf], 1, "quicker")): self.assertEqual(table.word(swaps, others), (n, word), (swaps, others))
        self.write("k3s.csv", K3S, ["x86_64-swap-1 swap ok a>b 0-3 9 5 1 10 9", "x86_64-swap-2 swap slow a>b 0-3 9 5 1 95 9", "x86_64-swap-3 swap gone a>b 0-3 9 5 1  9", "x86_64-reboot-1 reboot ok a>a 0-3 0 0  40 9", "x86_64-reboot-2 reboot bad a>a 0-3 0 0  30 9", "x86_64-kexec-1 kexec ok a>b 0-3 0 0  99 9", "x86_64-busy-1 swap ok a>b 0-3 9 5 1 50 9", "x86_64-busy-reboot-1 reboot ok a>a 0-3 0 0  60 9", "aarch64-swap-1 swap ok a>b 0-3 9 5 1 1 9"])
        with open(os.path.join(table.R, "k3s.csv"), "a", newline="") as h: csv.writer(h).writerow([*"x86_64-reboot-3 reboot ok a>a 0-3 0 0  5 9".split(" "), "older"])
        text = table.rule(); self.assertEqual(len(text.splitlines()), 5); self.assertNotIn("aarch64", text)
        self.assertEqual(text.splitlines()[2:], ["| without load | reboot | 10.0 to 95.0, and 1 without a time, which counts as slowest | 30.0 to 40.0 | 1 of 3 | **not quicker** |", "| without load | `kexec` | 10.0 to 95.0, and 1 without a time, which counts as slowest | 99.0 | 2 of 3 | **often quicker** |", "| under load, others | reboot | 50.0 | 60.0 | 1 of 1 | **quicker** |"])
    def test_four_kept_of_four_is_not_a_lost_one(self):
        rows = lambda *n: [dict(held_same=str(i)) for i in n]
        self.assertEqual(table.held(rows(4, 5, 5)), "5 of 5, in 1 older run 4 of 4"); self.assertEqual(table.held(rows(4, 4)), "in 2 older runs 4 of 4"); self.assertEqual(table.held(rows(0)), "0 of 5"); self.assertEqual(table.held([]), "")
    def test_no_good_run_leaves_the_cells_empty(self):
        self.write("k3s.csv", K3S, ["aarch64-busy-1 swap lost a>b 0-3 9 5 1 1 9"]); self.assertTrue(table.k3s().endswith("| 0 of 1 |  |  | bad: 1.0 |  |  |"))
        self.write("k3s.csv", K3S, ["aarch64-busy-1 swap no_before" + " " * 7]); self.assertTrue(table.k3s().endswith("| 0 of 1 |  |  |  |  |  |"))
    def test_what_ran_before_a_swap_under_load(self):
        "the same machine: one run ends in the boot in which the next begins"
        runs = ["x86_64-swap-1", "x86_64-busy-1", "x86_64-busy-2", "x86_64-busy-3", "x86_64-busy-4", "x86_64-busy-kexec-1", "x86_64-busy-5", "x86_64-kill-save-1", "x86_64-busy-6", "x86_64-reboot-1", "x86_64-kill-save-2", "x86_64-kexec-1", "x86_64-busy-7", "x86_64-swap-2"]
        self.write("k3s.csv", K3S, [f"{r} {'swap' if 'busy-k' not in r else 'kexec'} ok a>b 0-3 9 5 1 {10 + i} 9" for i, r in enumerate(runs)])
        for i, (began, ended, at) in enumerate((("a", "b", 1), ("b", "c", 2), ("c", "d", 3), ("fresh", "e", 1), ("f", "g", 9), ("x", "h", 1), ("h", "i", 2), ("i", "i", 3), ("i", "j", 4), ("z", "f", 8), ("i", "i", 3.5), ("j", "k", 5), ("k", "l", 6), ("k", "m", 7))): self.raw(runs[i], began, ended, at)
        self.assertEqual([table.before(r) for r in table.rows("k3s.csv")], [None, runs[0], runs[1], None, runs[9], None, runs[5], runs[6], runs[10], None, runs[7], runs[8], runs[11], runs[11]])
        for text in (table.k3s(), table.short()):
            l = [x.split(" | ") for x in text.splitlines() if "**swap** while" in x]; self.assertEqual([(x[1].split(", ")[1].split(":")[0], x[2], x[5]) for x in l], [("right after a change without load", "3 of 3", "11.0 to 22.0"), ("others", "4 of 4", "12.0 to 18.0")])
        self.assertEqual([table.way(dict(run=r)) for r in (runs[11], runs[13])], ["kexec", "swap"])
        self.raw("x86_64-later-1", "q", "fresh", 99); self.assertIsNone(table.before(dict(run="x86_64-busy-3")))      # not in the table, and after it
    def test_the_short_one_leaves_out_ways_and_not_runs(self):
        lines = table.short().splitlines()[2:]; self.assertEqual(len(lines), 3); self.assertIn("| 2 of 3 |", lines[1]); self.assertIn("normal reboot", lines[0]); self.assertIn("eight programs", lines[2]); self.assertNotIn("kill", "".join(lines))
    def test_bad_runs_are_named(self):
        text = table.bad(); self.assertEqual(len(text.splitlines()), 4); self.assertIn("lost/pod", text); self.assertIn("raw-cuts/x-seal-0-3) | rows_lost", text)
    def test_a_changed_number_is_seen(self):
        doc = table.fill("a\n<!-- k3s -->\n\n<!-- end -->\nb <!-- other -->\n<!-- cuts -->\nold\n<!-- end -->\n"); self.assertEqual(table.fill(doc), doc); self.assertNotIn("old", doc)
        self.assertIn("text that stays", table.fill("<!-- cuts -->\n<!-- end -->\ntext that stays\n<!-- k3s -->\nold\n<!-- end -->\n"))      # an empty block once ate all up to the next end
        wrong = doc.replace("2 of 3", "3 of 3", 1); self.assertNotEqual(table.fill(wrong), wrong)
        with self.assertRaises(SystemExit): table.fill("no mark")
if __name__ == "__main__": unittest.main()
