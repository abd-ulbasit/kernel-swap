# Does ordinary shared memory stay in place across kexec, without a copy? Runs only in the throwaway machine.
# save <MiB>: fill MAP_SHARED|MAP_ANONYMOUS memory, hand it to the kernel's live update interface, then stay alive holding it.
# load:       take it back on the new kernel and compare the checksum.
import ctypes, fcntl, json, mmap, os, re, struct, sys, time, zlib
IO = lambda n: (0xBA << 8) | n                      # _IO() of include/uapi/linux/liveupdate.h, v7.3
CREATE, RETRIEVE, S_PRESERVE, S_RETRIEVE, S_FINISH = IO(0), IO(1), IO(0x40), IO(0x41), IO(0x42)
NAME, NOTE, TOKEN = b"swap", "/root/inplace.json", 0x51AB
def session(fd, cmd):
    b = bytearray(struct.pack("Ii64s", 72, -1, NAME)); fcntl.ioctl(fd, cmd, b); return struct.unpack_from("i", b, 4)[0]
def on_fd(s, cmd, fd):
    b = bytearray(struct.pack("=IiQ", 16, fd, TOKEN)); fcntl.ioctl(s, cmd, b); return struct.unpack_from("i", b, 4)[0]
def crc(m, mb):
    c = 0
    for i in range(mb): c = zlib.crc32(m[i << 20:(i + 1) << 20], c)
    return c
if sys.argv[1] == "save":
    mb = int(sys.argv[2]); m = mmap.mmap(-1, mb << 20, flags=mmap.MAP_SHARED | mmap.MAP_ANONYMOUS)
    for i in range(mb): m[i << 20:(i + 1) << 20] = os.urandom(1 << 20)
    a = ctypes.addressof(ctypes.c_char.from_buffer(m)); r = next(l.split()[0] for l in open("/proc/self/maps") if int(l.split("-")[0], 16) <= a < int(re.match(r"\w+-(\w+)", l)[1], 16))
    lo, hi = (int(x, 16) for x in r.split("-")); fd = os.open(f"/proc/self/map_files/{lo:x}-{hi:x}", os.O_RDWR)
    want = crc(m, mb); avail = lambda: int(re.search(r"MemAvailable:\s+(\d+)", open("/proc/meminfo").read())[1]) // 1024
    b4 = avail(); t = time.perf_counter(); s = session(os.open("/dev/liveupdate", os.O_RDWR), CREATE); on_fd(s, S_PRESERVE, fd); t = time.perf_counter() - t
    json.dump(dict(mb=mb, crc=want, offset=a - lo, kernel=os.uname().release), open(NOTE, "w")); os.sync()
    print(f"preserved {mb} MiB in {t * 1000:.1f} ms, extra RAM {b4 - avail()} MiB, kernel {os.uname().release}", flush=True)
    while True: time.sleep(60)
n = json.load(open(NOTE)); t = time.perf_counter(); s = session(os.open("/dev/liveupdate", os.O_RDWR), RETRIEVE); fd = on_fd(s, S_RETRIEVE, -1)
m = mmap.mmap(fd, n["mb"] << 20); m[n["offset"]]; t = time.perf_counter() - t; ok = crc(m, n["mb"]) == n["crc"]
fcntl.ioctl(s, S_FINISH, bytearray(struct.pack("II", 8, 0)))
print(f"retrieved {n['mb']} MiB in {t * 1000:.1f} ms, checksum {'ok' if ok else 'BAD'}, {n['kernel']} -> {os.uname().release}"); sys.exit(not ok)
