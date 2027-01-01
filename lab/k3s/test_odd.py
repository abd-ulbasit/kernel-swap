# odd.sh look must notice when the two pods that talk stay silent after a swap. Made-up logs, no machine.
# Each case is a way in which an earlier form of the check said "ok" to a bad swap, or could have.
import os, platform, subprocess, sys, tempfile
H = os.path.dirname(os.path.abspath(__file__)); ODD = os.path.join(H, "..", "guest", "odd.sh")
AHEAD, OPEN = 475.25, 30.0                                     # the pod's clock is ahead of the node's by this, and the traffic is open at this time of the node
def shim(d, name, text):
    with open(os.path.join(d, name), "w") as f: f.write("#!/bin/bash\n" + text + "\n")
    os.chmod(os.path.join(d, name), 0o755)
def look(times, ahead=AHEAD, other=99.5, log="5.00 step early-hold\n20.00 step compare\n30.00 step open\n30.02 step nudge\n"):
    "the output of 'odd.sh look' when the pod heard the other at these times after the opening. The other pod's clock is ahead by something else"
    with tempfile.TemporaryDirectory() as d:
        w = lambda n, t: (os.makedirs(os.path.dirname(os.path.join(d, n)), exist_ok=True), open(os.path.join(d, n), "w").write(t))
        row = "odd-talk-a\tapp\tcontainerd://1\t0\ttrue\n"; w("odd-before.txt", row); w("odd-kernel.txt", "7.2.11\n"); w("log.txt", log)
        for pid, id, by in ((76, "0", other), (77, "1", ahead)): w(f"proc/{pid}/timens_offsets", f"monotonic 1 0\nboottime {int(by // 1)} {round(by % 1 * 1e9)}\n"); w(f"tasks/{id}/init.pid", str(pid))
        w("pod.txt", "1 7.2.11 ok\n" + "".join(f"heard the other at {AHEAD + OPEN + t:.2f}\n" for t in times) + "9 7.3.11 ok\n")
        shim(d, "kubectl", f'''case "$*" in *"get pods"*) printf '{{"items":[{{"metadata":{{"name":"odd-talk-a"}},"status":{{"containerStatuses":[{{"name":"app","containerID":"containerd://1","restartCount":0,"ready":true}}]}}}}]}}';; *--tail=1*) tail -n1 {d}/pod.txt;; *logs*) cat {d}/pod.txt;; esac''')
        shim(d, "pgrep", "echo 76; echo 77"); shim(d, "uname", "echo 7.3.11")
        if platform.system() == "Darwin": shim(d, "tac", 'exec tail -r "$@"'); shim(d, "grep", 'exec /opt/homebrew/bin/ugrep "$@"')
        r = subprocess.run(["bash", ODD, "look"], env={**os.environ, "PATH": d + ":" + os.environ["PATH"], "K": "kubectl", "D": d, "LOG": d + "/log.txt", "PROC": d + "/proc", "TASKS": d + "/tasks"}, capture_output=True, text=True, timeout=20, stdin=subprocess.DEVNULL)
        return [l for l in r.stdout.split("\n") if "heard the other" in l and "odd-talk-a heard" in l], r.stdout + r.stderr
steady = lambda start, n=140: [start + i / 10 for i in range(n)]
def check(name, times, good, silence=None, **more):
    line, all = look(times, **more); want = "ok   " if good else "BAD  "
    assert len(line) == 1 and line[0].startswith(want), (name, line, all)
    assert silence is None or f"longest silence was {silence} s" in line[0], (name, line)
check("at once", steady(.1), True, "0.1"); check("2.9 s later", steady(2.9), True, "2.9")
check("11.5 s later, as before the fix", steady(11.5), False, "11.5")
check("lines that had waited in the pod since before", [-3.0, -2.9] + steady(11.5), False, "11.5")
check("one word and then silence", [.1], False); check("silence in the middle", steady(.1, 40) + steady(9), False)
check("it stops after a while", steady(.1, 60), False); check("never", [], False)
check("only the last opening counts", steady(.1), True, "0.1", log="3.00 step open\n5.00 step early-hold\n30.00 step open\n")
check("a clock that is behind", [t - 480.5 for t in steady(.1)], True, "0.1", ahead=AHEAD - 480.5)
print("OK")
