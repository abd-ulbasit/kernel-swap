import csv, os, sys, tempfile, unittest
sys.path.insert(0, os.path.dirname(os.path.abspath(__file__)))
from importlib import import_module
imp = import_module("import")
def put(path, text):
    os.makedirs(os.path.dirname(path), exist_ok=True)
    with open(path, "w") as h: h.write(text)
class T(unittest.TestCase):
    def setUp(self):
        t = tempfile.TemporaryDirectory(); self.addCleanup(t.cleanup); self.a, self.b, self.r = (os.path.join(t.name, x) for x in ("a", "b", "results"))
        for f, mark in ((self.a, "one"), (self.b, "two")):
            put(f"{f}/k3s.csv", "run,way,result\nx86_64-swap-1,swap,ok\nx86_64-swap-2,swap,\"bad, very\"\nx86_64-busy-1,swap,ok\n"); put(f"{f}/cuts.csv", "run,step,delay_s,result\nx86_64-save-0.5-1,save,0.5,ok\n")
            for d in ("raw-k3s/x86_64-swap-1", "raw-k3s/x86_64-swap-2", "raw-k3s/x86_64-busy-1", "raw-cuts/x86_64-save-0.5-1"): put(f"{f}/{d}/marks.json", mark + d)
    def test_numbers_go_on(self):
        self.assertEqual(imp.take(self.a, "c0ffee1", self.r), ["x86_64-swap-1", "x86_64-swap-2", "x86_64-busy-1", "x86_64-save-0.5-1"])
        self.assertEqual(imp.take(self.b, "c0ffee2", self.r), ["x86_64-swap-3", "x86_64-swap-4", "x86_64-busy-2", "x86_64-save-0.5-2"])
        got = imp.rows(f"{self.r}/k3s.csv"); self.assertEqual([(r["run"], r["result"]) for r in got][3:], [("x86_64-swap-3", "ok"), ("x86_64-swap-4", "bad, very"), ("x86_64-busy-2", "ok")])
        self.assertEqual([r["version"] for r in got], ["c0ffee1"] * 3 + ["c0ffee2"] * 3)
        with open(f"{self.r}/raw-k3s/x86_64-swap-4/marks.json") as h: self.assertEqual(h.read(), "tworaw-k3s/x86_64-swap-2")
    def test_never_twice(self):
        imp.take(self.a, "c0ffee1", self.r); before = imp.rows(f"{self.r}/k3s.csv")
        with self.assertRaises(SystemExit): imp.take(self.a, "c0ffee1", self.r)
        self.assertEqual(imp.rows(f"{self.r}/k3s.csv"), before)
    def test_nothing_is_copied_when_one_is_missing(self):
        os.remove(f"{self.a}/raw-cuts/x86_64-save-0.5-1/marks.json"); os.rmdir(f"{self.a}/raw-cuts/x86_64-save-0.5-1")
        with self.assertRaises(SystemExit): imp.take(self.a, "c0ffee1", self.r)
        self.assertFalse(os.path.exists(self.r))
    def test_a_run_that_was_cut_off_is_not_forgotten(self):
        put(f"{self.a}/raw-k3s/x86_64-swap-3/before.json", "{}")
        with self.assertRaisesRegex(SystemExit, "x86_64-swap-3: raw files without a row"): imp.take(self.a, "c0ffee1", self.r)
        put(f"{self.b}/raw-cuts/x86_64-swap-1/before.json", "{}")           # a row in the other table is none
        with self.assertRaisesRegex(SystemExit, "raw-cuts/x86_64-swap-1: raw files without a row"): imp.take(self.b, "c0ffee1", self.r)
        self.assertFalse(os.path.exists(self.r))
    def test_what_has_no_row_is_named(self):
        put(f"{self.a}/raw-odd/0.txt", "x"); put(f"{self.a}/raw-use/0.txt", "x"); put(f"{self.a}/node.log", "x")
        self.assertEqual(imp.rest(self.a), ["raw-odd/0.txt", "raw-use/0.txt"]); self.assertEqual(imp.rest(self.b), [])
    def test_a_run_without_a_processor_is_not_taken(self):
        "the lab asks the machine for its name, and one that hangs does not answer"
        put(f"{self.a}/k3s.csv", "run,way,result\n-swap-1,swap,no before\n"); put(f"{self.a}/raw-k3s/-swap-1/host.txt", "x")
        with self.assertRaisesRegex(SystemExit, "-swap-1: no processor"): imp.take(self.a, "c0ffee1", self.r)
    def test_empty(self):
        with self.assertRaises(SystemExit): imp.take(self.r, "c0ffee1", self.r)
    def test_check_sees_a_changed_row(self):
        import json, test_judge
        for name, result in (("a-swap-1", "ok"), ("a-swap-2", "not really")):
            for k, v in test_judge.GOOD.items(): put(f"{self.r}/raw-k3s/{name}/{k}.json", json.dumps(v))
        row = imp.judge.judge(f"{self.r}/raw-k3s/a-swap-1", "swap")
        with open(f"{self.r}/k3s.csv", "w", newline="") as h:
            w = csv.DictWriter(h, ["run", *row]); w.writeheader(); w.writerow(dict(row, run="a-swap-1")); w.writerow(dict(row, run="a-swap-2", result="better than ok"))
        self.assertEqual([b.split(":")[0] for b in imp.check(self.r)], ["a-swap-2"])
if __name__ == "__main__": unittest.main()
