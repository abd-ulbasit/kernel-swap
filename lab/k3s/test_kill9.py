# kill9.sh has to hit in time. A killer that begins to look when the step is under way can find CRIU gone already: then nothing was broken, and the run shows nothing.
# This runs kill9.sh with pretend tools. It cannot show that the real pause.py stops a real process: that is for a run on a node.
import os, subprocess, sys, tempfile, unittest
H = os.path.join(os.path.dirname(os.path.abspath(__file__)), "..", "guest")
# python3 -I pause.py <step> <seconds> <since> <command...>: stands for the tool that is stopped until the command says a line
PYTHON = f"#!{sys.executable} -I" + r'''
import os, subprocess, sys
def call(x):
    with open(os.environ["D"] + "/calls", "a") as h: h.write(x + "\n")
call(f"stopped {sys.argv[3]} {sys.argv[5]}"); p = subprocess.Popen(sys.argv[6:], stdout=subprocess.PIPE); p.stdout.readline(); call("goes on"); sys.exit(p.wait())
'''
PKILL = r'''#!/bin/bash
echo "pkill $*" >> "$D/calls"; n=$(grep -c pkill "$D/calls"); [ "$n" -ge "$HITS" ]
'''
class Kill9(unittest.TestCase):
    def go(self, *args, hits=3):
        with tempfile.TemporaryDirectory() as d:
            for name, text in {"python3": PYTHON, "pkill": PKILL, "timeout": '#!/bin/bash\nshift; exec "$@"\n', "dmesg": '#!/bin/bash\necho "kernel-swap: step save"\n', "bash": '#!/bin/sh\nshift; exec /bin/bash "$K" "$@"\n'}.items():
                with open(f"{d}/{name}", "w") as h: h.write(text)
                os.chmod(f"{d}/{name}", 0o755)
            with open(d + "/kmsg", "w"): pass
            r = subprocess.run(["/bin/bash", H + "/kill9.sh", *args], env={"PATH": f"{d}:{os.environ['PATH']}", "D": d, "K": H + "/kill9.sh", "HITS": str(hits), "KMSG": d + "/kmsg"}, capture_output=True, text=True, timeout=30)
            with open(d + "/calls") as h, open(d + "/kmsg") as k: return r.returncode, h.read().splitlines(), k.read()
    def test_it_looks_before_the_tool_goes_on(self):
        for since in ("now", "booted"):
            code, calls, said = self.go(since, "save", "0", "criu", hits=30)
            with self.subTest(since): self.assertEqual((code, calls[:2], calls.count("pkill -9 -x criu")), (0, [f"stopped save {since}", "pkill -9 -x criu"], 30), calls); self.assertLess(calls.index("goes on"), 30, "the tool waits for a CRIU that it has to start itself"); self.assertIn("kill9: criu killed at step save", said)
    def test_the_tool_itself_is_hit_while_it_stands_still(self):
        code, calls, said = self.go("now", "hold", "0", hits=1); self.assertEqual((code, calls), (0, ["stopped hold now", "pkill -9 -x kernel-swap", "goes on"])); self.assertIn("kill9: kernel-swap killed at step hold", said)
    def test_with_a_delay_nobody_is_stopped(self):
        code, calls, said = self.go("now", "save", "0.2", "kernel-swap", hits=1); self.assertEqual((code, calls), (0, ["pkill -9 -x kernel-swap"])); self.assertIn("killed at step save", said)
if __name__ == "__main__": unittest.main()
