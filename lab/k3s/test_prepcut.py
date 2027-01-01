# prepcut.sh with a machine that is only played: which cut comes when, and what happens when the machine does not come back.
import os, re, shutil, subprocess, sys, tempfile, unittest
H = os.path.dirname(os.path.abspath(__file__)); sys.path.insert(0, H)
import prepjudge
from test_prepjudge import LAB, TOOL
VM = r'''#!/bin/bash
s=$STATE; echo "$1 ${2:-}" >> $s/calls; c=$1; shift
case "$c ${1:-}" in
"start "*) echo x >> $s/boots; [ -e $s/refuse ] && { rm $s/refuse; echo "the disk is still in use" >&2; exit 1; }; touch $R/vm/serial.raw; sleep 300 > /dev/null 2>&1 & echo $! > $R/vm/pid; cp $s/now $s/disk; exit 0;;
"stop "*) rm -f $R/vm/pid;;
"waitup "*) n=$(wc -l < $s/boots | tr -d ' '); [ -e $R/vm/pid ] && ! grep -qx "$n" $s/silent;;
"ssh sha256sum"*) echo "$(printf 'ab%.0s' $(seq 1 32))  -";;
*" list") echo "boot b$(wc -l < $s/boots | tr -d ' ')"; cat $s/base $s/now;;
*" away") : > $s/now;;
*" safe") cat $s/tool > $s/now;;
*" first") : > $s/now;;
*" go "*) [ -e $s/broken ] && { echo "prepare ended with 1"; exit 0; }; case $1 in *again) echo "first prepare ended with 1";; esac; cat ${LOSES:-$s/tool} > $s/now; echo "PREPARED in 7 ms"; exec sleep 2;;      # ssh itself gives up after some seconds
esac'''
class Script(unittest.TestCase):
    def play(self, first="now", cuts=4, silent=(), make=(), **env):
        with tempfile.TemporaryDirectory() as t:
            shutil.copytree(H, f"{t}/lab/k3s", ignore=shutil.ignore_patterns("__pycache__")); os.makedirs(f"{t}/vm"); os.makedirs(f"{t}/s")
            for name, text in (("vm.sh", VM), ("s/base", "d 755 /etc/systemd/system \n"), ("s/tool", "\n".join(TOOL + LAB) + "\n"), ("s/now", ""), ("s/boots", ""), ("s/silent", "".join(f"{n}\n" for n in silent)), *((f"s/{m}", "") for m in make)):
                with open(f"{t}/{name}", "w") as h: h.write(text)
            os.chmod(f"{t}/vm.sh", 0o755)
            with open(f"{t}/vm/pid", "w") as h, open(f"{t}/vm/serial.raw", "w"): h.write(subprocess.run("sleep 300 > /dev/null 2>&1 & echo $!", shell=True, capture_output=True, text=True).stdout)      # no child of this test: a killed child stays in /proc
            p = subprocess.run(["bash", f"{t}/lab/k3s/prepcut.sh", "new", first, str(cuts)], env=dict(os.environ, VM=f"{t}/vm.sh", STATE=f"{t}/s", R=t, OUT=f"{t}/out", ARGS="x86_64 4 8192", **{k: v.replace("@", t) for k, v in env.items()}), capture_output=True, text=True, timeout=120)
            self.files = sorted(os.listdir(f"{t}/out/prepcut")) if os.path.isdir(f"{t}/out/prepcut") else []; self.code = p.returncode; self.said = p.stdout + p.stderr
            with open(f"{t}/s/calls") as h: self.calls = h.read().splitlines()
            try:
                with open(f"{t}/vm/pid") as h: subprocess.run(["kill", h.read().strip()], capture_output=True)
            except FileNotFoundError: pass
            if not os.path.exists(f"{t}/out/prepcut/machine.txt"): return []
            with open(f"{t}/out/prepcut/machine.txt") as h: return prepjudge.judge(h.read())
    def test_the_kinds_follow_in_turn(self):
        for first, want in (("now", ["now", "later", "again", "now"]), ("again", ["again", "now"])):
            r = self.play(first, len(want)); self.assertEqual([(x["kind"], x["result"], x["lab"]) for x in r], [(k, "whole", "whole") for k in want], self.said); self.assertEqual(self.code, 0)
            for x in r: self.assertTrue(8000 <= x["after_ms"] < 9000 if x["kind"] == "later" else x["after_ms"] < 1000, x)
    def test_a_loss_is_seen(self): self.assertEqual([x["result"][:13] for x in self.play(cuts=1, LOSES="@/s/base")], ["lost 18 of 18"], self.said)
    def test_a_disk_that_is_still_held(self): self.assertEqual([(x["result"], x["silent"]) for x in self.play(cuts=1, make=["refuse"])], [("whole", "")], self.said)
    def test_silent_once(self):
        r = self.play(cuts=2, silent=[1]); self.assertEqual([(x["result"], x["silent"]) for x in r], [("whole", "once"), ("whole", "")], self.said); self.assertIn("1-silent.console", self.files)
    def test_silent_for_good_ends_the_machine(self):
        r = self.play("again", cuts=3, silent=[2, 3]); self.assertEqual([x["result"] for x in r], ["whole", "silent"], self.said); self.assertIn("2-silent-again.console", self.files)
        r = self.play(cuts=3, silent=[1, 2]); self.assertEqual([x["result"] for x in r], ["silent"], self.said)
    def test_a_prepare_that_fails_cuts_nothing(self):
        r = self.play(cuts=1, make=["broken"]); self.assertEqual([x["result"] for x in r], ["prepare failed"], self.said); self.assertNotIn("start x86_64", self.calls)
    def test_an_unknown_kind(self): self.assertEqual(subprocess.run(["bash", f"{H}/prepcut.sh", "new", "soon"], env=dict(os.environ, ARGS="x", OUT=tempfile.mkdtemp()), capture_output=True).returncode, 2)
if __name__ == "__main__": unittest.main()
