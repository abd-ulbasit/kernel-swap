# Does a table show every run, also a bad one, and does the check see a number that somebody changed by hand?
import csv, importlib.util, os, tempfile, unittest
H = os.path.dirname(os.path.abspath(__file__)); spec = importlib.util.spec_from_file_location("table", os.path.join(H, "table.py")); table = importlib.util.module_from_spec(spec); spec.loader.exec_module(table)
K3S = "run way result kernels cpus pods_same held_same longest_wait_s outage_s ready_s".split()
class Test(unittest.TestCase):
    def setUp(self):
        t = tempfile.TemporaryDirectory(); self.addCleanup(t.cleanup); self.addCleanup(setattr, table, "R", table.R); table.R = t.name
        self.write("k3s.csv", K3S, ["x86_64-swap-1 swap ok a>b 0-3 9 5 3 2 21", "x86_64-swap-2 swap ok a>b 0-3 9 5 4  23.44", "x86_64-swap-3 swap lost|pod a>b 0-3 8 5 99 99 99", "x86_64-kill-save-1-1 killed ok a>a 0-3 9 5 1 1 7", "x86_64-reboot-1 reboot ok a>a 0-3 0 0   88", "aarch64-busy-1 swap ok a>b 0-3 9 5 1 1 9"])
        self.write("cuts.csv", "run step delay_s result kernels commits ready_s".split(), ["x-seal-0-1 seal 0 ok a>a 30 9", "x-seal-0-2 seal 0 ok a>a 20 8", "x-seal-0-3 seal 0 rows_lost a>a 5 7", "x-killed-mounts-0-1 killed-mounts 0 ok a>a 6 7"])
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
        self.assertEqual(lines[1], "| x86_64 | **swap** | 2 of 3 | 9 of 9 | 5 of 5 | 2.0 (1 runs) | 3.0 to 4.0 | 21.0 to 23.4 |"); self.assertIn("| 0 of 9 | 0 of 5 |  |  | 88.0 |", lines[0])
        self.assertEqual(table.cuts().splitlines()[2:], ["| x | `seal` | 0 | 2 of 3 | 20 to 30 | 8.0 to 9.0 |", "| x | none: `kill -9` of the tool at `mounts` | 0 | 1 of 1 | 6 | 7.0 |"])
    def test_no_kind_of_run_is_left_out(self):
        self.write("k3s.csv", K3S, ["aarch64-full-save-1 failed ok a>a 0-3 9 5 1 1 9"]); self.assertIn("the disk is full", table.k3s())
        self.write("k3s.csv", K3S, ["aarch64-new-1 swap ok a>b 0-3 9 5 1 1 9"]); self.assertRaises(SystemExit, table.k3s)
        self.write("cuts.csv", "run step delay_s result kernels commits ready_s".split(), ["x-wrote-nudge-12-1 wrote-nudge 12 ok a>a 30 9"]); self.assertIn("| `nudge`, after the database wrote on for a while | 12 |", table.cuts())
    def test_ways_under_load_are_rows_of_their_own(self):
        self.write("k3s.csv", K3S, ["x86_64-busy-1 swap ok a>b 0-3 9 5 1 11 9", "x86_64-busy-reboot-1 reboot ok a>a 0-3 0 0  22 9", "x86_64-busy-kexec-1 kexec ok a>b 0-3 0 0  33 9", "x86_64-reboot-1 reboot ok a>a 0-3 0 0  44 9"])
        for text in (table.k3s(), table.short()): self.assertEqual([(l.split(" | ")[1], l.split(" | ")[5]) for l in text.splitlines()[2:]], [(table.WAYS[w], n) for w, n in (("reboot", "44.0"), ("busy-reboot", "22.0"), ("busy-kexec", "33.0"), ("busy", "11.0"))])
    def test_four_kept_of_four_is_not_a_lost_one(self):
        rows = lambda *n: [dict(held_same=str(i)) for i in n]
        self.assertEqual(table.held(rows(4, 5, 5)), "5 of 5, in 1 older run 4 of 4"); self.assertEqual(table.held(rows(4, 4)), "in 2 older runs 4 of 4"); self.assertEqual(table.held(rows(0)), "0 of 5"); self.assertEqual(table.held([]), "")
    def test_no_good_run_leaves_the_cells_empty(self):
        self.write("k3s.csv", K3S, ["aarch64-busy-1 swap lost a>b 0-3 9 5 1 1 9"]); self.assertTrue(table.k3s().endswith("| 0 of 1 |  |  |  |  |  |"))
    def test_the_short_one_leaves_out_ways_and_not_runs(self):
        lines = table.short().splitlines()[2:]; self.assertEqual(len(lines), 3); self.assertIn("| 2 of 3 |", lines[1]); self.assertIn("normal reboot", lines[0]); self.assertIn("eight programs", lines[2]); self.assertNotIn("kill", "".join(lines))
    def test_bad_runs_are_named(self):
        text = table.bad(); self.assertEqual(len(text.splitlines()), 4); self.assertIn("lost/pod", text); self.assertIn("raw-cuts/x-seal-0-3) | rows_lost", text)
    def test_a_changed_number_is_seen(self):
        doc = table.fill("a\n<!-- k3s -->\n\n<!-- end -->\nb <!-- other -->\n<!-- cuts -->\nold\n<!-- end -->\n"); self.assertEqual(table.fill(doc), doc); self.assertNotIn("old", doc)
        wrong = doc.replace("2 of 3", "3 of 3", 1); self.assertNotEqual(table.fill(wrong), wrong)
        with self.assertRaises(SystemExit): table.fill("no mark")
if __name__ == "__main__": unittest.main()
