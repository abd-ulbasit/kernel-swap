# The shell around a cut, run as it is against a pretend machine and database: no VM. What it must get right for "cut:wrote-<step>":
# pause the tool, cut after the step began, and note the commits before the jump, the commits at the cut and the images on disk.
import contextlib, json, os, shutil, signal, subprocess, sys, tempfile, time, unittest
from concurrent.futures import ThreadPoolExecutor
H = os.path.dirname(os.path.abspath(__file__))
sys.path.insert(0, H)
from test_cut import GOOD
# vm.sh: answers what cut.sh asks a machine. The swap writes the console as the tool would, and the database moves on with it.
VM = r'''#!/bin/bash
D=$(cd "$(dirname "$0")/.." && pwd); line() { echo "1.0 [ 2.0] kernel-swap: step $1" >> "$D/vm/serial.log"; }
case "$1 $2" in
start*) echo x >> "$D/tries"; [ "$(wc -l < "$D/tries")" -gt "${REFUSE:-0}" ] || exit 1; echo "$*" >> "$D/calls"; echo "started"; touch "$D/booted";;
stop*) echo "$*" >> "$D/calls";;
*facts.sh*jq*) ;;
*facts.sh*) f=before; [ -e "$D/booted" ] && f=after; cat "$D/$f.json";;
*kill9.sh*) echo "$2" >> "$D/calls";;
*"uname -r"*) echo 7.3.11;;
*"kernel-swap swap"*) ( for s in jump early-hold; do line $s; sleep .4; done; touch "$D/open"; for s in open nudge mark-done; do line $s; done ) > /dev/null 2>&1 & ;;
*'*.img'*) echo "${IMAGES-12}";;
*left.sh*) cat "$D/left.json";;
esac
'''
# commits.py: commits stop while the traffic is closed, as the real writer's would.
COMMITS = '''import json, os, sys, time
D = os.path.dirname(os.path.abspath(__file__)) + "/../.."; what, state = sys.argv[1], sys.argv[3]
def note(path, v):
    with open(path + ".new", "w") as h: json.dump(v, h)
    os.replace(path + ".new", path)
RUN = os.environ.get("KS_RUN")
def tell(n): note(state, dict(confirmed=n, run=RUN)); note(os.path.dirname(state) + "/writer.json", dict(run=RUN, confirmed=n, last=time.time(), stopped="", at=time.time()))
if what == "write":
    n = 40; tell(n)
    while not os.path.exists(D + "/vm/serial.log") or os.path.getsize(D + "/vm/serial.log") == 0: time.sleep(.02)
    while not os.path.exists(D + "/open"): time.sleep(.02)
    for _ in range(int(os.environ.get("MORE", "50"))): n += 1; tell(n); time.sleep(.005)
    while True: tell(n); time.sleep(.05)
else:
    with open(state) as h: n = json.load(h)["confirmed"]
    note(sys.argv[4], dict(run=RUN, confirmed=n, found=n, result="ok"))
'''
CASES = dict(good=("wrote-mark-done", {}), little=("wrote-mark-done", dict(MORE="5", IMAGES="0")), ssh=("wrote-mark-done", dict(IMAGES="ssh: no route")), other=("wrote-record", {}), held=("wrote-mark-done", dict(REFUSE="3")))
def end(p):
    "cut.sh and everything it left running: a broken one waits for minutes"
    with contextlib.suppress(ProcessLookupError): os.killpg(p.pid, signal.SIGKILL)
    p.wait()
def lab(d, machine):
    "a copy of the lab with the pretend machine and database in it; returns how to start cut.sh there"
    os.makedirs(d + "/lab/k3s"); os.makedirs(d + "/vm")
    for f in ("cut.sh", "watch.py", "cutjudge.py", "judge.py"): shutil.copy(f"{H}/{f}", d + "/lab/k3s")
    files = {"lab/vm.sh": VM, "lab/k3s/commits.py": COMMITS, "vm/serial.log": "", "vm/pid": str(machine.pid), **{f"{k}.json": json.dumps(GOOD[k]) for k in ("before", "after", "left")}}
    for name, text in files.items():
        with open(f"{d}/{name}", "w") as h: h.write(text)
    os.chmod(d + "/lab/vm.sh", 0o755)
    return lambda step, delay, env: dict(args=["bash", d + "/lab/k3s/cut.sh", step, delay], env={**os.environ, "GUEST": "127.0.0.1", "ARGS": "aarch64 4 3072", "RAW": d + "/raw", "CSV": d + "/cuts.csv", "WARM": ".5", **env})
def cut(d, step, env):
    "one cut.sh; returns what it said and the folder of the run"
    machine = subprocess.Popen(["sleep", "30"])
    try:
        p = subprocess.Popen(**lab(d, machine)(step, "1.5", env), stdout=subprocess.PIPE, stderr=subprocess.PIPE, text=True, start_new_session=True)
        try: r = subprocess.CompletedProcess(p.args, None, *p.communicate(timeout=20)); r.returncode = p.returncode
        finally: end(p)
    finally: machine.kill(); machine.wait()
    runs = os.listdir(d + "/raw") if os.path.isdir(d + "/raw") else []
    return r, d, (f"{d}/raw/{runs[0]}" if runs else None)
class Cut(unittest.TestCase):
    @classmethod
    def setUpClass(cls):
        "side by side, since each one waits for its pretend machine"
        dirs = {k: tempfile.TemporaryDirectory() for k in CASES}; [cls.addClassCleanup(t.cleanup) for t in dirs.values()]
        with ThreadPoolExecutor(len(CASES)) as p: cls.done = dict(zip(CASES, p.map(lambda k: cut(dirs[k].name, *CASES[k]), CASES)))
    def test_the_power_goes_12_s_after_the_step(self):
        "the name of the run says how long. Waiting them out is not needed: the folder is there at once"
        with tempfile.TemporaryDirectory() as d:
            machine = subprocess.Popen(["sleep", "30"]); start = lab(d, machine)("wrote-nudge", "0", {})
            p = subprocess.Popen(**start, stdout=subprocess.DEVNULL, stderr=subprocess.DEVNULL, start_new_session=True)
            try:
                until = time.time() + 10
                while not (os.path.isdir(d + "/raw") and os.listdir(d + "/raw")) and time.time() < until: time.sleep(.05)
                self.assertEqual(os.listdir(d + "/raw"), ["aarch64-wrote-nudge-12-1"])
            finally: end(p); machine.kill(); machine.wait()
    def marks(self, o):
        with open(o + "/marks.json") as h: return json.load(h)
    def test_wrote(self):
        r, d, o = self.done["good"]; m = self.marks(o)
        self.assertEqual((r.returncode, m["wrote"], m["cpus"]), (0, dict(paused=40, at_cut=90, images=12), "0-3"), r.stdout + r.stderr); self.assertGreater(m["ready"] - m["start"], .5)      # the pretend machine needs a second
        self.assertTrue(o.endswith("aarch64-wrote-mark-done-1.5-1"), o)
        with open(d + "/calls") as h: self.assertIn("kill9.sh boot mark-done 20 pause", h.read())
    def test_the_old_machine_lets_go_late(self):
        "On 1 January 2027 QEMU did not start once, about 30 ms after the kill, and it said nothing. The machine stayed off, and the cuts after it cut nothing."
        r, _, o = self.done["held"]; self.assertEqual(r.returncode, 0, r.stdout + r.stderr)
        with open(o + "/start.txt") as h: self.assertEqual(h.read(), "try 1 ended with 1\ntry 2 ended with 1\ntry 3 ended with 1\nstarted\n")
    def test_wrote_proves_nothing(self):
        r = self.done["little"][0]; self.assertEqual(r.returncode, 1); self.assertIn("only 5 commits", r.stdout); self.assertIn("no images", r.stdout)
    def test_no_count_of_images(self):
        r, _, o = self.done["ssh"]; self.assertEqual((r.returncode, self.marks(o)["wrote"]["images"]), (1, None), r.stdout + r.stderr)
    def test_only_between_open_and_delete(self):
        r, _, o = self.done["other"]; self.assertEqual((r.returncode, o), (2, None), r.stdout + r.stderr); self.assertIn("nudge or mark-done", r.stderr)
class Series(unittest.TestCase):
    def test_wrote(self):
        with tempfile.TemporaryDirectory() as t:
            with open(t + "/cut", "w") as h: h.write('#!/bin/bash\necho "$*"\n')
            os.chmod(t + "/cut", 0o755)
            run = lambda x: subprocess.run(["bash", H + "/series.sh", x], env={**os.environ, "CUT": t + "/cut", "OUT": t + "/out"}, capture_output=True, text=True, timeout=10)
            self.assertEqual((run("cut:wrote-mark-done").stdout, run("cut:wrote-nudge:9").stdout), ("wrote-mark-done 0\n", "wrote-nudge 9\n"))
            for x in ("cut:wrote-record", "cut:wrote-open"):
                with self.subTest(x): self.assertEqual(run(x).returncode, 2)
    def test_ways_under_load(self):
        with tempfile.TemporaryDirectory() as t:
            with open(t + "/run", "w") as h: h.write('#!/bin/bash\necho "$1 $RAW"\n')
            os.chmod(t + "/run", 0o755)
            r = subprocess.run(["bash", H + "/series.sh", "busy", "busy-reboot", "busy-kexec"], env={**os.environ, "RUN": t + "/run", "OUT": t + "/out"}, capture_output=True, text=True, timeout=10)
            self.assertEqual((r.returncode, r.stdout), (0, "".join(f"{w} {t}/out/raw-k3s\n" for w in ("busy", "busy-reboot", "busy-kexec"))))
if __name__ == "__main__": unittest.main()
