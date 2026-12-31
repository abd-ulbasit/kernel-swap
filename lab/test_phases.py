# The parser decides pass or fail, so each kind of failure is planted here and must be caught.
import csv, os, subprocess, sys, tempfile, unittest
HERE = os.path.dirname(os.path.abspath(__file__))
SERIAL = """100.000 @@ loaded cpus 4 rss_kb 1 avail_mb 1 kernel 7.2.11
100.100 @@ freeze-start
101.100 @@ dump-end
101.300 @@ sync-end img_kb 10240
101.310 @@ kexec-now
105.000 [    1.0] noise
106.300 @@ back-start uptime 4.00 kernel 7.3.11 cpus 4
106.400 @@ net-up
107.400 @@ restore-ok
107.500 @@ released
"""
CLIENT = "replies 90 | first: 1 pid 50 kernel 7.2.11-300.fc45 cpus 4 - | last: 90 pid 50 kernel 7.3.11-300.fc45 cpus 4 crc-ok | gaps (from, to, seconds): [(100.12, 107.7, 7.58)] | error: None"
class T(unittest.TestCase):
    def row(self, client=CLIENT, serial=SERIAL, host="18:00 up 1 day, load averages: 12.50 9.00 8.00\n"):
        with tempfile.TemporaryDirectory() as d:
            for name, text in (("client.txt", client), ("serial.txt", serial), ("host.txt", host)):
                with open(d + "/" + name, "w") as h: h.write(text)
            subprocess.run([sys.executable, "-I", HERE + "/phases.py", d, "x-1", "aarch64", "4", "10", "disk", "private", d + "/o.csv"], check=True, stdout=subprocess.DEVNULL)
            with open(d + "/o.csv") as h: return next(csv.DictReader(h))
    def test_good(self):
        r = self.row(); self.assertEqual(r["result"], "ok"); self.assertEqual(r["pause_s"], "7.58")
        self.assertEqual((r["save_s"], r["sync_s"], r["jump_s"], r["boot_s"], r["restore_s"], r["reconnect_s"], r["image_mib"]), ("1.0", "0.2", "1.0", "4.0", "1.0", "0.2", "10"))
    def bad(self, want, **k): self.assertIn(want, self.row(**k)["result"]); self.assertTrue(self.row(**k)["result"].startswith("FAIL"))
    def test_wrong_byte(self): self.bad("checksum", client=CLIENT.replace("crc-ok", "CRC-BAD"))
    def test_new_process(self): self.bad("pid changed", client=CLIENT.replace("90 pid 50", "90 pid 51"))
    def test_same_kernel(self): self.bad("kernel did not change", client=CLIENT.replace("7.3.11", "7.2.11"))
    def test_missing_cpus(self): self.bad("1 of 4 cpus", client=CLIENT.replace("cpus 4 crc-ok", "cpus 1 crc-ok"))
    def test_connection_lost(self): self.bad("client", client=CLIENT.replace("error: None", "error: ConnectionResetError(54)"))
    def test_no_client(self): self.bad("no replies", client="")
    def test_restore_failed(self): self.bad("RESTORE-FAIL", serial=SERIAL + "107.6 @@ RESTORE-FAIL Error x\n")
    def test_aborted_before_the_jump(self): self.bad("ABORT", serial=SERIAL + "100.2 @@ ABORT dump Error y\n")
    def test_longest_gap_is_the_pause(self):
        r = self.row(client=CLIENT.replace("[(100.12", "[(90.0, 90.6, 0.6), (100.12")); self.assertEqual((r["pause_s"], r["reconnect_s"]), ("7.58", "0.2"))
    def test_host_load_is_kept(self):
        self.assertEqual(self.row()["host_load"], "12.50"); self.assertEqual(self.row(host="18:00:01 up 1 day, load average: 3.10, 2, 1\n")["host_load"], "3.10")
unittest.main()
