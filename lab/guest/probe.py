# How fast is this machine right now? Direct writes and reads of 200 MB of random data, and hashing 200 MB.
# Printed before every freeze, so a slow run can be told apart from a slow computer.
import hashlib, mmap, os, sys, time
N, F = 50, (sys.argv[1] if len(sys.argv) > 1 else "/root") + "/probe.bin"; b = mmap.mmap(-1, 4 << 20); b.write(os.urandom(4 << 20))
def rate(work): t = time.monotonic(); work(); return round(N * 4.194304 / (time.monotonic() - t))
def write():
    fd = os.open(F, os.O_WRONLY | os.O_CREAT | os.O_TRUNC | os.O_DIRECT, 0o600)
    for _ in range(N): os.write(fd, b)
    os.fsync(fd); os.close(fd)
def read():
    fd = os.open(F, os.O_RDONLY | os.O_DIRECT)
    for _ in range(N): assert os.readv(fd, [b]) == 4 << 20
    os.close(fd)
def sha():
    h = hashlib.sha256()
    for _ in range(N): h.update(b)
print("write_mbs", rate(write), "read_mbs", rate(read), "hash_mbs", rate(sha)); os.unlink(F)
