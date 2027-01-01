# In the guest: stops kernel-swap at the moment when it begins a step, and lets it go on later. kill9.sh calls it.
# Between two steps there can be 3 ms. A shell that waits for grep and then looks for the process is too late for that, so this reads the kernel's log
# itself and looks for the process at every step before. A pause that came too late shows all the same: the next step is on the console before "paused".
# usage: pause.py <step> <seconds> now|booted [command...]      now: only what comes from now on. booted: also what this kernel said before
# The command makes something go wrong while the tool stands still, so that it never comes too late. It says one line when it is done, and may go on after that.
import os, signal, subprocess, sys, time
step, seconds, since = sys.argv[1], float(sys.argv[2]), sys.argv[3]
def tool():
    for p in os.listdir("/proc"):
        try:
            if p.isdigit() and open(f"/proc/{p}/comm").read() == "kernel-swap\n": yield int(p)
        except OSError: pass
log = os.open("/dev/kmsg", os.O_RDWR); os.nice(-20); pids = []
if since == "now": os.lseek(log, 0, os.SEEK_END)
while True:
    try: line = os.read(log, 8192)
    except BrokenPipeError: continue                             # lines were overwritten before this read them
    if b"kernel-swap: step " not in line: continue
    if line.split(b"\n")[0].endswith(b"kernel-swap: step " + step.encode()): break
    pids = list(tool())
pids = pids or list(tool())
for p in pids: os.kill(p, signal.SIGSTOP)
os.write(log, f"<3>kill9: kernel-swap paused at step {step}\n".encode())
fault = subprocess.Popen(sys.argv[4:], stdout=subprocess.PIPE) if sys.argv[4:] else None
if fault: fault.stdout.readline()
time.sleep(seconds)
for p in pids:
    try: os.kill(p, signal.SIGCONT)
    except ProcessLookupError: pass                              # the command may have killed it
os.write(log, f"<3>kill9: kernel-swap paused for {seconds:g} s at step {step}\n".encode())
if fault: sys.exit(fault.wait())
