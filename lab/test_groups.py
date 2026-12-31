import os, sys, unittest
sys.path.insert(0, os.path.dirname(os.path.abspath(__file__)))
import groups
class T(unittest.TestCase):
    def names(self, t): return [g["group"] for g in groups.choose(t)["include"]]
    def test_only_what_was_asked(self): self.assertEqual(self.names('["fast-disk", "cpus"]'), ["fast-disk", "cpus"])
    def test_all(self): self.assertEqual(self.names("all"), list(groups.GROUPS))
    def test_bad_input_fails(self):
        for t in ('["cpu"]', "[]", '"cpus"', '["cpus", "cpus"]', "{}"):
            with self.subTest(t), self.assertRaises(SystemExit): groups.choose(t)
    def test_fast_groups_get_the_speed(self):
        g = {x["group"]: x for x in groups.choose("all")["include"]}; self.assertEqual((g["fast-lazy"]["fast"], g["lazy"]["fast"]), ("1000000000", ""))
        self.assertIn("4:5000:prelazy:private", g["fast-prelazy"]["cases"].split())
if __name__ == "__main__": unittest.main()
