import os, sys, unittest
sys.path.insert(0, os.path.dirname(os.path.abspath(__file__)))
from commits import judge
R = lambda n: list(range(1, n + 1))
class T(unittest.TestCase):
    def test_good(self): self.assertEqual((judge(100, R(100)), judge(100, R(101))), ("ok", "ok"))
    def test_bad(self):
        for name, c, rows in (("lost the last", 100, R(99)), ("back in time", 100, R(40)), ("hole", 100, R(50) + list(range(52, 102))), ("empty", 100, []), ("too few", 5, R(5)), ("more than sent", 100, R(103)), ("odd tail", 100, R(100) + [102]), ("twice", 100, R(100) + [100])):
            with self.subTest(name): self.assertNotEqual(judge(c, rows), "ok")
if __name__ == "__main__": unittest.main()
