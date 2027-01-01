# run.sh as a whole, with a pretend machine. Does a good run come out good, and does every file carry the number of the run?
# Without this test a changed line in run.sh could stop asking what a swap left behind, and no later swap would be looked at for images that stay.
import json, os, re, shutil, subprocess, sys, tempfile, unittest
from concurrent.futures import ThreadPoolExecutor
H = os.path.dirname(os.path.abspath(__file__)); sys.path.insert(0, H)
from test_judge import GOOD, renew
import copy
# vm.sh: answers what run.sh asks a machine. What it was asked is kept in "calls".
VM = r'''#!/bin/bash
D=$(cd "$(dirname "$0")/.." && pwd); echo "$2" >> "$D/calls"
case "$2" in
uname) echo x86_64;;
*facts.sh*jq*) ;;
*facts.sh*) f=before; [ -e "$D/changed" ] && f=after; cat "$D/$f.json";;
*"uname -r"*) echo 7.3.11-300.fc45.x86_64;;
*"busy.sh start"*) touch "$D/writes";;
*"is-active busy"*) [ -e "$D/writes" ] && [ "$QUIET" != 1 ] && echo active || echo inactive;;
*"kernel-swap swap"*|*"systemctl reboot"*|*"systemctl kexec"*) [ "$QUIET" = after ] || rm -f "$D/writes"; touch "$D/changed";;
*"kernel-swap verify"*) echo '{"result": "ok", "changes": []}';;
*"dmesg | grep"*) [ -e "$D/changed" ] && echo 1 || echo 0;;
*"is-active kill9"*) exit 1;;
*result.json*) [ -e "$D/changed" ] && echo "{\"When\": \"2\", \"Outcome\": \"$SAID\"}" || echo '{"When": "1", "Outcome": "ok"}';;
*left.sh*) cat "$D/left.json";;
esac
'''
# clients.py: watches nothing, and says that the traffic stopped when the machine changed and came back soon.
CLIENTS = r'''
import json, os, sys, time
D = os.path.join(os.path.dirname(os.path.abspath(__file__)), "..", ".."); start = time.time(); c = json.load(open(D + "/clients.json"))
while not os.path.exists(D + "/changed"): time.sleep(.01)
t = os.path.getmtime(D + "/changed") - start
for h in c["held"].values(): h["slow"] = [[t + .01, .5]]; h["last_at"] = 400
for n in c["new"].values(): n["changes"] = [[.01, True], [t + .01, False], [t + .5, True]]
while not os.path.exists(sys.argv[2]): time.sleep(.01)
print(json.dumps({**c, "start": start, "seconds": 400, "run": os.environ.get("RUN_ID")}))
'''
def go(way, env={}, **change):
    "one run.sh; returns its row, the files of the run, and what the machine was asked"
    good = copy.deepcopy(GOOD)
    if way.startswith(("full", "kill")): good["after"].update(boot="b1", kernel=good["before"]["kernel"])
    if way.endswith("reboot") or way.endswith("kexec"): renew(good["after"])
    for k, f in change.items(): f(good[k])
    with tempfile.TemporaryDirectory() as d:
        for folder in ("lab/k3s", "raw"): os.makedirs(f"{d}/{folder}")
        for name in ("run.sh", "judge.py"): shutil.copy(f"{H}/{name}", f"{d}/lab/k3s/{name}")
        for name, text in {"lab/vm.sh": VM, "lab/k3s/clients.py": CLIENTS, **{f"{k}.json": json.dumps(good[k]) for k in ("before", "after", "left", "clients")}}.items():
            with open(f"{d}/{name}", "w") as h: h.write(text)
        os.chmod(d + "/lab/vm.sh", 0o755)
        r = subprocess.run(["bash", d + "/lab/k3s/run.sh", way], env={**os.environ, "GUEST": "127.0.0.1", "RAW": d + "/raw", "CSV": d + "/k3s.csv", "WARM": ".3", "SETTLE": "0", "SAID": "ok", "QUIET": "0", **env}, capture_output=True, text=True, timeout=60)
        o = f"{d}/raw/{os.listdir(d + '/raw')[0]}"; files = {}
        for name in os.listdir(o):
            with open(f"{o}/{name}") as h: files[name] = h.read()
        with open(d + "/calls") as h: return r, files, h.read()
SEAL = {"SAID": "failed before the jump: seal: the disk of / has 9 MB free, and the way back needs 258 MB"}
CASES = {"swap": ("swap",), "busy": ("busy",), "reboot": ("reboot",), "kexec": ("kexec",), "busy-reboot": ("busy-reboot",), "busy-kexec": ("busy-kexec",), "kill": ("kill:hold",), "full": ("full:seal", SEAL), "full, and it jumped": ("full:seal",)}
class Run(unittest.TestCase):
    @classmethod
    def setUpClass(cls):
        "side by side, since each one waits for its pretend machine"
        with ThreadPoolExecutor(4) as p:
            cls.done = dict(zip(CASES, p.map(lambda k: go(*CASES[k]), CASES))); cls.dirty = go("swap", left=lambda l: l.update(images=7)); cls.quiet = go("busy-reboot", {"QUIET": "1"}); cls.still = go("busy-kexec", {"QUIET": "after"})
    def test_good(self):
        for name in CASES:
            r, files, _ = self.done[name]
            with self.subTest(name): (self.assertIn("does not report a failed save", r.stdout) if "jumped" in name else self.assertIn("'result': 'ok'", r.stdout, r.stderr)); self.assertEqual(r.returncode, "jumped" in name)
    def test_every_file_has_the_number_of_the_run(self):
        seen = set()
        for name, (_, files, _) in self.done.items():
            numbers = {k: json.loads(v).get("run") for k, v in files.items() if k.endswith(".json")}; want = {"before.json", "after.json", "clients.json", "marks.json"} | ({"left.json"} if not name.endswith(("reboot", "kexec")) else set())
            with self.subTest(name): self.assertEqual(set(numbers), want); self.assertEqual(len(set(numbers.values())), 1); self.assertRegex(numbers["marks.json"], "^[0-9a-f]{16}$"); seen.add(numbers["marks.json"])
        self.assertEqual(len(seen), len(CASES))
    def test_who_wrote_to_the_disk_is_noted(self):
        for name, (_, files, calls) in self.done.items():
            busy = name.startswith("busy"); writers = json.loads(files["marks.json"])["writers"]
            with self.subTest(name): self.assertEqual(writers, dict(before="active", after="inactive") if busy else None); self.assertEqual("busy.sh start" in calls, busy); self.assertEqual("systemctl reboot" in calls, name.endswith("reboot")); self.assertEqual("systemctl kexec" in calls, name.endswith("kexec"))
        self.assertIn("the eight programs: inactive before", self.quiet[0].stdout); self.assertEqual(self.quiet[0].returncode, 1)
        self.assertIn("the eight programs: active before, active after", self.still[0].stdout); self.assertEqual(self.still[0].returncode, 1)
    def test_what_a_swap_left_behind_is_asked_and_judged(self):
        r, files, calls = self.dirty; self.assertIn("left.sh", calls); self.assertEqual(json.loads(files["left.json"])["images"], 7); self.assertIn("left behind: images 7", r.stdout); self.assertEqual(r.returncode, 1)
if __name__ == "__main__": unittest.main()
