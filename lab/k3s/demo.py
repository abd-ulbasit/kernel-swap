# A two-minute show for a screen recording: one change of the kernel under a running k3s node, seen by a client outside.
# Everything on the screen is measured while you watch. Nothing is prepared and nothing is cut: a failed swap looks like one.
# usage: demo.py <host> [--dry-run: show the screens, do not swap]   needs lab/vm.sh started, lab/k3s/node.sh done, the tool installed
import json, os, subprocess, sys, threading, time
H = os.path.dirname(os.path.abspath(__file__)); sys.path.insert(0, H)
import clients
VM = os.path.join(H, "..", "vm.sh"); B, G, R, Y, D, N = ("\033[1m", "\033[32m", "\033[31m", "\033[33m", "\033[2m", "\033[0m") if sys.stdout.isatty() else ("",) * 6
def guest(cmd, wait=20):
    try: return subprocess.run([VM, "ssh", cmd], capture_output=True, text=True, timeout=wait).stdout.strip()
    except subprocess.TimeoutExpired: return ""
def facts():
    try: return json.loads(guest("bash /root/facts.sh"))
    except ValueError: return None
def say(text="", pause=0.0): print(text, flush=True); time.sleep(pause)
def key(p): return (p["name"], p["uid"], json.dumps(p["containers"]))
def table(f, old=None):
    was = {key(p) for p in old["pods"]} if old else None
    say(f"  {B}{'POD':<44}{'READY':<7}{'RESTARTS':<10}{'CONTAINER'}{N}")
    for p in sorted(f["pods"], key=lambda p: p["name"]):
        note = "" if was is None else (f"  {G}same container{N}" if key(p) in was else f"  {R}CHANGED{N}")
        say(f"  {p['name']:<44}{'yes' if p['ready'] else 'no':<7}{sum(c[1] for c in p['containers']):<10}{p['containers'][0][0].split('//')[-1][:12]}{note}")
class Client(threading.Thread):
    "one connection to the memory pod: each answer carries a counter and the process's secret, which exists only in its memory"
    def __init__(self, host):
        super().__init__(daemon=True); self.ask = clients.memory(host, 200); self.n = 0; self.first = self.id = None; self.last = time.time(); self.longest = 0.0; self.holes = 0; self.error = ""; self.stop = False
    def run(self):
        self.last = time.time()                      # only now: the wait before the first question is not the pod's
        try:
            while not self.stop:
                n, who = self.ask(); now = time.time(); self.longest = max(self.longest, now - self.last); self.last = now
                self.first = self.first or who; self.holes += self.n and n != self.n + 1; self.n, self.id = n, who; time.sleep(.05)
        except Exception as e: self.error = type(e).__name__
def live(c, start, until, limit):
    "one line that keeps moving until until() is true"
    end = time.time() + limit; done = False
    while time.time() < end and not c.error and not (done := until()):
        quiet = time.time() - c.last; word = f"{G}answering{N}" if quiet < 1 else f"{Y}waiting {quiet:4.1f} s{N}"
        print(f"\r\033[K  {time.time() - start:5.1f} s   answers {c.n:<6} process {c.id.split('@')[1][:8] if c.id else '?'}   {word}", end="", flush=True); time.sleep(.1)
    print(); return done
def main(host, dry):
    say(f"\n{B}A new Linux kernel under running pods{N}\n", 1); f = facts() or sys.exit("the node does not answer")
    say(f"{D}$ uname -r{N}\n  {f['kernel']}", 1); say(f"\n{D}$ kubectl get pods -A{N}"); table(f); c = Client(host); before = c.ask.check(); c.start(); time.sleep(1)
    say(f"\nOne client outside holds one connection to the pod {B}memory{N}. Its 500 MiB of random data has a checksum: {before}\n"); start = time.time(); live(c, start, lambda: time.time() > start + 4, 6)
    to = guest("case $(uname -r) in 7.2.*) ls /lib/modules | grep ^7.3;; *) ls /lib/modules | grep ^7.2;; esac").split("\n")[0]
    say(f"\n{D}$ kernel-swap swap --to {to}{N}"); start = time.time()
    if not dry: guest(f"nohup kernel-swap swap --to {to} >/root/swap.out 2>&1 </dev/null &")
    new = [None]
    def look():
        while not c.stop:
            g = facts() if not dry else f
            if g and (dry or g["boot"] != f["boot"]) and len(g["pods"]) == len(f["pods"]) and all(p["ready"] for p in g["pods"]): new[0] = g; return
            time.sleep(1)
    threading.Thread(target=look, daemon=True).start(); ok = live(c, start, lambda: new[0] is not None and time.time() - c.last < 1, 180); c.stop = True; c.join(5)
    if not ok or c.error: say(f"\n{R}{B}The swap did not work.{N} {c.error}\n" + guest("tail -5 /root/swap.out; tail -5 /var/lib/kernel-swap-log/log.txt")); return 1
    g = new[0]; after = c.ask.check(); say(f"\n{D}$ uname -r{N}\n  {B}{g['kernel']}{N}", 1); say(f"\n{D}$ kubectl get pods -A{N}"); table(g, f)
    same = {key(p) for p in f["pods"]} == {key(p) for p in g["pods"]}; good = same and c.first == c.id and not c.holes and before == after == "crc-ok" and (dry or g["kernel"] != f["kernel"])
    mark = lambda x: f"{G}yes{N}" if x else f"{R}NO{N}"
    say(f"\n  new kernel            {mark(g['kernel'] != f['kernel'])}\n  every pod untouched   {mark(same)}\n  same connection, same process, no answer lost   {mark(c.first == c.id and not c.holes)}\n  same 500 MiB in memory   {mark(before == after == 'crc-ok')}\n  longest wait for an answer   {c.longest:.1f} s\n")
    return 0 if good else 1
if __name__ == "__main__": sys.exit(main(sys.argv[1], "--dry-run" in sys.argv))
