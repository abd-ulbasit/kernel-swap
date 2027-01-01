# dead.sh up to the moment when the disk dies, with a pretend machine, and timeouts.sh with a pretend /proc.
# Without the first test a run could begin on a node whose pods still start: after a normal reboot the API repeats the old status for a while, and every pod looks ready.
import copy, json, os, shutil, subprocess, sys, tempfile, unittest
H = os.path.dirname(os.path.abspath(__file__)); sys.path.insert(0, H)
from test_judge import GOOD, renew
# The answers to facts.sh after the reboot, in turn. The last one is repeated.
VM = r'''#!/bin/bash
D=$(cd "$(dirname "$0")/.." && pwd); echo "$*" >> "$D/calls"
case "$*" in
*write-error*) [ -e "$D/marked" ];;
*"systemctl reboot"*) touch "$D/rebooted";;
*facts.sh*) [ -e "$D/rebooted" ] || { cat "$D/old.json"; exit; }; n=$(cat "$D/n" 2>/dev/null || echo 0); echo $((n + 1)) > "$D/n"; f="$D/new$n.json"; [ -e "$f" ] || f=$D/last.json; cat "$f";;
*timeouts.sh*) echo '{"podinfo-1-a": 3}';;
*--unit=dead*) exit 1;;
esac
'''
CLIENTS = "import os, sys, time\nwhile not os.path.exists(sys.argv[2]): time.sleep(.01)\nprint('{}')\n"
def go(marked, *answers):
    "the files of a run that ends where the disk should die, and what the machine was asked"
    with tempfile.TemporaryDirectory() as d:
        for folder in ("lab/k3s", "raw", "vm"): os.makedirs(f"{d}/{folder}")
        for name in ("dead.sh", "deadjudge.py", "judge.py"): shutil.copy(f"{H}/{name}", f"{d}/lab/k3s/{name}")
        texts = {"lab/vm.sh": VM, "lab/k3s/clients.py": CLIENTS, "vm/serial.log": "", "old.json": json.dumps(GOOD["before"]), "last.json": json.dumps(answers[-1]), **{f"new{i}.json": json.dumps(a) for i, a in enumerate(answers)}}
        if marked: texts["marked"] = ""
        for name, text in texts.items():
            with open(f"{d}/{name}", "w") as h: h.write(text)
        os.chmod(d + "/lab/vm.sh", 0o755); subprocess.run(["bash", d + "/lab/k3s/dead.sh", "new", "seal", "dead"], env={**os.environ, "GUEST": "127.0.0.1", "RAW": d + "/raw", "CSV": d + "/dead.csv", "WARM": "0", "PAUSE": "0", "CALM": "4"}, capture_output=True, text=True, timeout=60)
        files = {}
        for name in os.listdir(d + "/raw/dead-seal-1"):
            with open(f"{d}/raw/dead-seal-1/{name}") as h: files[name] = h.read()
        with open(d + "/calls") as h: return files, h.read()
def after_reboot(**change): f = copy.deepcopy(GOOD["before"]); renew(f); f.update(change); return f
class Dead(unittest.TestCase):
    def test_the_old_status_after_a_reboot(self):
        stale = copy.deepcopy(GOOD["before"]); stale["boot"] = "b2"; mixed = after_reboot(); mixed["pods"][0]["containers"] = stale["pods"][0]["containers"]; starting = after_reboot(); starting["pods"][3]["ready"] = False
        for name, answers in {"old status": [stale], "one old container": [mixed], "a pod starts": [starting], "no name service yet": [after_reboot(dns="TimeoutError")], "no Traefik yet": [after_reboot(web="000")], "a pod is missing": [after_reboot(pods=after_reboot()["pods"][1:])]}.items():
            with self.subTest(name):
                good = after_reboot(log=[7, 7, 7, 0]); files, _ = go(True, *answers, good); before = json.loads(files["before.json"]); self.assertEqual(before["log"], [7, 7, 7, 0])
    def test_without_a_reboot_nobody_asks_for_new_containers(self):
        files, calls = go(False, GOOD["before"]); self.assertEqual(json.loads(files["before.json"])["pods"], GOOD["before"]["pods"]); self.assertNotIn("systemctl reboot", calls); self.assertEqual(json.loads(files["timeouts.json"])["before"], {"podinfo-1-a": 3})
    def test_the_count_of_each_pod(self):
        "The kernel names its counters in one line and gives the numbers in the next, and the order is not the same in every kernel."
        with tempfile.TemporaryDirectory() as t:
            tasks = t + "/run/k3s/containerd/io.containerd.runtime.v2.task/k8s.io/"
            for i, (pod, comm, stat) in enumerate([("podinfo-1-a", "pause", "IpExt: TCPAbortOnTimeout\nIpExt: 9\nTcpExt: A TCPAbortOnTimeout B\nTcpExt: 1 4 2\n"), ("traefik-2-b", "pause", "TcpExt: TCPAbortOnTimeout A\nTcpExt: 0 7\n"), ("podinfo-1-a", "podinfo", "TcpExt: TCPAbortOnTimeout\nTcpExt: 99\n")]):
                os.makedirs(tasks + str(i)); os.makedirs(f"{t}/proc/{i + 50}/net")
                for name, text in {f"{tasks}{i}/init.pid": str(i + 50), f"{tasks}{i}/config.json": json.dumps({"annotations": {"io.kubernetes.cri.sandbox-name": pod}}), f"{t}/proc/{i + 50}/comm": comm + "\n", f"{t}/proc/{i + 50}/net/netstat": stat}.items():
                    with open(name, "w") as h: h.write(text)
            os.makedirs(tasks + "gone")
            r = subprocess.run(["bash", H + "/timeouts.sh"], env={**os.environ, "ROOT": t}, capture_output=True, text=True); self.assertEqual(json.loads(r.stdout), {"podinfo-1-a": 4, "traefik-2-b": 0}, r.stderr)
if __name__ == "__main__": unittest.main()
