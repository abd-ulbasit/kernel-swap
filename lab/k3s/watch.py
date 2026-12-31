# Waits for a line in the machine's console log, then waits a moment, then cuts the power: the machine's process is killed at once.
# This loses everything the guest had not written yet. It does not lose what the disk had accepted but not made safe yet, as a real power cut can.
# With "-" for the pid file it only waits: then the machine does it itself.
# usage: watch.py <console log> <pid file> <text> <delay s> <max wait s>   prints the time of the cut; exit 1 if the text never came. Says "watching" on stderr when it is ready
import os, signal, sys, time
def wait(log, text, limit):
    "Only lines written after the start count: the log may hold the same step from an earlier swap."
    end = time.time() + limit; f = open(log, errors="replace"); f.seek(0, 2); rest = ""; print("watching", file=sys.stderr, flush=True)
    while time.time() < end:
        rest += f.read(); *lines, rest = rest.split("\n")
        if any(l.rstrip().endswith(text) for l in lines): return True
        time.sleep(.002)
    return False
if __name__ == "__main__":
    log, pid, text, delay, limit = sys.argv[1:6]
    if not wait(log, text, float(limit)): sys.exit(f"'{text}' did not come in {limit} s")
    time.sleep(float(delay))
    if pid != "-":
        with open(pid) as h: os.kill(int(h.read()), signal.SIGKILL)
    print(time.time())
