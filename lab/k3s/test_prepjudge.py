# The judge of the power cuts after `prepare`. One good machine is written here, then damaged in one place at a time.
import os, sys, unittest
H = os.path.dirname(os.path.abspath(__file__)); sys.path.insert(0, H)
import prepjudge
TOOL = ["d 755 /usr/local/libexec/kernel-swap ", "d 755 /etc/systemd/system/sysinit.target.wants "] + [f"f 644 {p} " for p in prepjudge.FILES] + [f"{'ab' * 32}  {p}" for p in prepjudge.FILES] + \
    ["l 777 /etc/systemd/system/sysinit.target.wants/kernel-swap-hold.service /etc/systemd/system/kernel-swap-hold.service", "l 777 /etc/systemd/system/multi-user.target.wants/kernel-swap-boot.service /etc/systemd/system/kernel-swap-boot.service",
     "unit kernel-swap-boot enabled", "unit kernel-swap-hold enabled"]
LAB = ["f 755 /usr/local/bin/kernel-swap ", f"{'ab' * 32}  /usr/local/bin/kernel-swap"]
def added(lines): return ["> " + l for l in lines] + ["< unit kernel-swap-boot not-found"] * ("unit kernel-swap-boot enabled" in lines)      # what systemd said before is gone then, and that is no loss
def cut(n, kind, boots, start=(), after=None, words=None):
    ms = 8003 if kind == "later" else 4
    words = words if words is not None else (["first prepare ended with 1"] if kind == "again" else []) + ["PREPARED in 210 ms", f"cut {ms} ms after the word"]
    return [f"== {n} {kind}", "-- start", f"boot {boots[0]}", *start, "-- cut", *words, "-- after", f"boot {boots[1]}", *(added(TOOL + LAB) if after is None else after)]
def machine(*cuts, whole=None, version="new"): return "\n".join([f"== machine {version} {'ab' * 32}", *cuts[0], "-- whole", "boot b2", *(added(TOOL + LAB) if whole is None else whole), *[l for c in cuts[1:] for l in c]]) + "\n"
def rows(text): return prepjudge.judge(text)
class Judge(unittest.TestCase):
    def one(self, **k):
        kind = k.pop("kind", "now"); return rows(machine(cut(1, kind, "b1 b2".split(), **k)))[0]
    def test_good(self):
        got = rows(machine(cut(1, "now", ("b1", "b2")), cut(2, "later", ("b2", "b3")), cut(3, "again", ("b3", "b4"))))
        self.assertEqual([(r["n"], r["kind"], r["result"], r["lab"]) for r in got], [(1, "now", "whole", "whole"), (2, "later", "whole", "whole"), (3, "again", "whole", "whole")])
        self.assertEqual((got[0]["version"], got[0]["prepare_ms"], got[1]["after_ms"]), ("new", 210, 8003))
    def test_each_line_of_the_tool_counts(self):
        for l in TOOL:
            with self.subTest(l): self.assertIn("lost 1 of 18: ", self.one(after=added([x for x in TOOL + LAB if x != l]))["result"])
    def test_all_gone(self): self.assertTrue(self.one(after=added(LAB))["result"].startswith("lost 18 of 18: "))
    def test_another_content_is_a_loss(self):
        self.assertIn("lost 1 of 18", self.one(after=added([x.replace("ab", "cd", 1) if x == TOOL[9] else x for x in TOOL + LAB]))["result"])
    # The fault of the lab and the one of the tool hid each other before.
    def test_the_labs_copy_is_told_apart(self):
        r = self.one(after=added(TOOL)); self.assertEqual((r["result"], r["lab"]), ("whole", "lost"))
        r = self.one(after=added(LAB)); self.assertEqual((r["result"][:4], r["lab"]), ("lost", "whole"))
    def test_something_of_the_machine_is_gone(self): self.assertIn("lost", self.one(after=added(TOOL + LAB) + ["< f 644 /etc/systemd/system/k3s.service "])["result"])
    def test_not_clean_before(self): self.assertIn("not clean before", self.one(start=added(TOOL[:1]))["result"])
    def test_never_cut(self):
        self.assertEqual(self.one(words=["prepare ended with 1"])["result"], "prepare failed"); self.assertEqual(self.one(words=["PREPARED in 210 ms"])["result"], "never cut")
    def test_a_look_that_failed_is_not_clean(self):
        self.assertEqual(rows(machine([l for l in cut(1, "now", ("b1", "b2")) if l != "boot b1"]))[0]["result"], "no look before the cut")
        self.assertEqual(self.one(after=[])["result"][:4], "lost"); text = machine(cut(1, "now", ("b1", "b2")), cut(2, "later", ("b2", "b9"))).replace("boot b9\n", ""); self.assertEqual(rows(text)[1]["result"], "no look after the cut")
    def test_silent_once_is_told(self): r = self.one(words=["PREPARED in 210 ms", "cut 4 ms after the word", "silent once"]); self.assertEqual((r["result"], r["silent"]), ("whole", "once"))
    def test_same_boot(self): self.assertEqual(rows(machine(cut(1, "now", ("b1", "b1"))))[0]["result"], "same boot")
    def test_silent(self):
        r = rows("\n".join([f"== machine new {'ab' * 32}", "== 1 now", "-- start", "boot b1", "-- cut", "PREPARED in 9 ms", "cut 4 ms after the word", "-- after", "SILENT"]))
        self.assertEqual(r[0]["result"], "silent")
    def test_the_time_of_the_cut(self):
        for kind, ms in (("now", 1001), ("later", 7999), ("later", 9001), ("again", 1001)):
            with self.subTest(kind): self.assertIn("cut at the wrong time", self.one(kind=kind, words=["first prepare ended with 1", "PREPARED in 9 ms", f"cut {ms} ms after the word"])["result"])
    def test_again_says_how_the_first_one_ended(self):
        self.assertEqual(self.one(kind="again")["first"], "1"); self.assertIn("no first prepare", self.one(kind="again", words=["PREPARED in 9 ms", "cut 4 ms after the word"])["result"])
    # If the list of what has to be there is too short, nothing can be missing.
    def test_the_measure_itself_is_looked_at(self):
        for l in TOOL[2:]:
            with self.subTest(l), self.assertRaisesRegex(ValueError, "after prepare and sync"): rows(machine(cut(1, "now", ("b1", "b2")), whole=added([x for x in TOOL + LAB if x != l])))
        with self.assertRaisesRegex(ValueError, "after prepare and sync"): rows("\n".join([f"== machine new {'ab' * 32}", *cut(1, "now", ("b1", "b2"))]))
        with self.assertRaisesRegex(ValueError, "another program"): rows(machine(cut(1, "now", ("b1", "b2"))).replace("machine new ab", "machine new cd"))
    def test_cut_short_or_mixed(self):
        with self.assertRaisesRegex(ValueError, "no part 'after'"): rows(machine(cut(1, "now", ("b1", "b2"))[:-23]))
        for text in ("", "nothing\n"):
            with self.assertRaises(ValueError): rows(text)
    def test_sums(self):
        got = rows(machine(cut(1, "now", ("b1", "b2"), after=added(LAB)), cut(2, "later", ("b2", "b3")), cut(3, "again", ("b3", "b4"), after=added(LAB)), cut(4, "now", ("b4", "b4"))))
        self.assertEqual(prepjudge.sums(got), [("new", "first cut", "now", 1, 1, 0), ("new", "later cuts", "again", 1, 1, 0), ("new", "later cuts", "later", 1, 0, 0), ("new", "later cuts", "now", 1, 0, 1)])
if __name__ == "__main__": unittest.main()
