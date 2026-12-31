# fit.py turns measured pauses into the 8 GB verdict, so wrong arithmetic here would decide the project. Known lines go in, known answers must come out.
import csv, os, subprocess, sys, tempfile, unittest
H = os.path.dirname(os.path.abspath(__file__))
COLS = "result,arch,cpus,pod_mib,mode,memory,pause_s,down_s,save_s,sync_s,jump_s,boot_s,net_wait_s,restore_s,reconnect_s,disk_write_mbs,disk_read_mbs".split(",")
def rows(a, b, sizes=(250, 500, 1000, 2000), n=3, wobble=0, last=0, result="ok"):
    for s in sizes:
        for i in range(n):
            p = a + b * s + wobble * (i - 1) + (last if s == sizes[-1] else 0)
            yield dict(zip(COLS, [result, "aarch64", "4", s, "disk", "private", 99, p, b * s, 0, 1, a - 2, 0, 1, 0, 1000, 1000]))
class T(unittest.TestCase):
    def run_fit(self, rs, *extra):
        with tempfile.TemporaryDirectory() as d:
            with open(d + "/r.csv", "w", newline="") as h: w = csv.DictWriter(h, COLS); w.writeheader(); w.writerows(rs)
            return subprocess.run([sys.executable, "-I", H + "/fit.py", d + "/r.csv", "aarch64", "4", "disk", "private", *extra], capture_output=True, text=True)
    def test_straight_line(self):
        r = self.run_fit(rows(6, .003)); self.assertEqual(r.returncode, 0, r.stderr); self.assertIn("8192 MiB: 30.6 s", r.stdout); self.assertIn("misses by 0%", r.stdout)
    def test_middle_of_the_runs_is_used(self): self.assertIn("8192 MiB: 30.6 s", self.run_fit(rows(6, .003, wobble=2)).stdout)
    def test_a_line_that_misses_the_largest_size_gives_no_number(self):
        r = self.run_fit(rows(6, .003, last=4)); self.assertEqual(r.returncode, 1); self.assertIn("misses by", r.stdout); self.assertNotIn("8192", r.stdout)
    def test_just_inside_the_limit(self): self.assertEqual(self.run_fit(rows(6, .003, last=1.7)).returncode, 0)
    def test_the_largest_size_is_not_part_of_the_fit(self): self.assertIn("8192 MiB: 30.6 s", self.run_fit(rows(6, .003, last=1)).stdout)
    def test_too_few_runs(self): r = self.run_fit(rows(6, .003, n=2)); self.assertEqual(r.returncode, 1); self.assertIn("needs 3 good runs", r.stdout)
    def test_failed_runs_do_not_count(self): self.assertEqual(self.run_fit(rows(6, .003, result="FAIL: x")).returncode, 1)
    def test_other_cases_do_not_leak_in(self):
        o = [dict(r, cpus="1", down_s=99) for r in rows(6, .003)] + [dict(r, mode="lazy", down_s=99) for r in rows(6, .003)]
        self.assertIn("8192 MiB: 30.6 s", self.run_fit(list(rows(6, .003)) + o).stdout)
unittest.main(argv=["test_fit.py"])
