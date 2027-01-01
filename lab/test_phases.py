# The parser decides pass or fail, so each kind of failure is planted here and must be caught.
import contextlib, copy, csv, io, json, os, random, runpy, sys, tempfile, unittest
HERE = os.path.dirname(os.path.abspath(__file__))
SERIAL = """99.000 @@ probe write_mbs 900 read_mbs 1800 hash_mbs 1500
100.000 @@ loaded cpus 4 rss_kb 1 avail_mb 1 kernel 7.2.11
100.100 @@ freeze-start
101.100 @@ dump-end
101.300 @@ sync-end img_kb 10240
101.310 @@ kexec-now
105.000 [    1.0] noise
106.300 @@ back-start uptime 4.00 kernel 7.3.11-300.fc45 cpus 4
106.400 @@ net-up
107.400 @@ restore-ok
107.500 @@ released
"""
who = dict(pid="50", token="ab12", cpus="4", crc="crc-ok")
CLIENT = dict(first=dict(who, n="1", kernel="7.2.11-300.fc45"), last=dict(who, n="90", kernel="7.3.11-300.fc45"), count=90, gaps=[[100.12, 107.7]], error=None, full_read_before_s=.1, full_read_after_s=.2)
def client(**k):
    c = copy.deepcopy(CLIENT)
    for x, v in k.items():
        if "_" in x and x.split("_")[0] in ("first", "last"): c[x.split("_")[0]][x.split("_", 1)[1]] = v
        else: c[x] = v
    return json.dumps(c)
class T(unittest.TestCase):
    def row(self, client=json.dumps(CLIENT), serial=SERIAL, host="18:00 up 1 day, load averages: 12.50 9.00 8.00\n", mode="disk", mb="10"):
        with tempfile.TemporaryDirectory() as d:
            for name, text in (("client.txt", client), ("serial.txt", serial), ("host.txt", host)):
                if text is not None:
                    with open(d + "/" + name, "w") as h: h.write(text)
            sys.argv = ["phases.py", d, "x-1", "aarch64", "4", mb, mode, "private", d + "/o.csv"]
            with contextlib.redirect_stdout(io.StringIO()): runpy.run_path(HERE + "/phases.py")
            with open(d + "/o.csv") as h: return next(csv.DictReader(h))
    def bad(self, want, **k):
        r = self.row(**k)["result"]; self.assertTrue(r.startswith("FAIL"), r); self.assertIn(want, r)
    def test_good(self):
        r = self.row(); self.assertEqual(r["result"], "ok"); self.assertEqual(r["pause_s"], "7.58")
        self.assertEqual((r["save_s"], r["sync_s"], r["jump_s"], r["boot_s"], r["net_wait_s"], r["restore_s"], r["reconnect_s"], r["image_mib"]), ("1.0", "0.2", "1.0", "4.0", "0.1", "1.0", "0.2", "10"))
        self.assertEqual((r["read_before_s"], r["read_after_s"], r["kernels"]), ("0.1", "0.2", "7.2.11>7.3.11"))
    def test_files_of_two_runs(self):
        "each file is good, but they do not belong together"
        for name, gap in (("long before", [-500.0, -492.4]), ("just before", [95.0, 107.7]), ("ends before the program runs", [100.12, 106.9]), ("never ends", [100.12, 198.0]), ("after it", [107.6, 115.0])):
            with self.subTest(name): self.bad("the pause does not fit the swap", client=client(gaps=[gap]))
        self.assertEqual(self.row(client=client(gaps=[[100.12, 197.4]]))["result"], "ok"); self.bad("came back in kernel 7.3.11-300.fc45, the client saw 5.4.0-evil", client=client(last_kernel="5.4.0-evil"))
    def test_never_mixes_two_table_layouts(self):
        with tempfile.TemporaryDirectory() as d:
            with open(d + "/o.csv", "w") as h: h.write("run,arch\nx,y\n")
            sys.argv = ["phases.py", d, "x-1", "aarch64", "4", "10", "disk", "private", d + "/o.csv"]
            with self.assertRaises(SystemExit) as e, contextlib.redirect_stdout(io.StringIO()): runpy.run_path(HERE + "/phases.py")
            self.assertIn("other columns", str(e.exception))
            with open(d + "/o.csv") as h: self.assertEqual(h.read(), "run,arch\nx,y\n")
    def test_time_the_node_was_down(self): self.assertEqual(self.row()["down_s"], "7.4")
    def test_network_and_nudge_are_kept(self):
        self.assertEqual((self.row()["net"], self.row()["nudged"]), ("", ""))
        r = self.row(host="qemu q accel kvm net tap\n18:00 up 1 day, load averages: 12.50 9 8\n", serial=SERIAL + "107.6 @@ nudged 1 clients\n"); self.assertEqual((r["result"], r["net"], r["nudged"]), ("ok", "tap", "1"))
    def test_speed_of_the_machine_is_kept(self):
        r = self.row(); self.assertEqual((r["disk_write_mbs"], r["disk_read_mbs"], r["hash_mbs"]), ("900", "1800", "1500"))
    def test_wrong_byte(self): self.bad("checksum", client=client(last_crc="CRC-BAD"))
    def test_wrong_from_the_start(self): self.bad("checksum", client=client(first_crc="CRC-BAD"))
    def test_new_process(self): self.bad("pid changed", client=client(last_pid="51"))
    def test_restarted_with_the_same_pid(self): self.bad("token changed", client=client(last_token="cd34"))
    def test_same_kernel(self): self.bad("kernel did not change", client=client(last_kernel="7.2.11-300.fc45"))
    def test_missing_cpus(self): self.bad("1 of 4 cpus", client=client(last_cpus="1"))
    def test_counter_fell(self): self.bad("counter", client=client(last_n="3"))
    def test_counter_jumped(self): self.bad("counter", client=client(last_n="95"))
    def test_crawling_connection(self): self.bad("other slow replies", client=client(gaps=[[100.12, 107.7], [107.8, 112.7], [112.8, 117.7]]))
    def test_connection_lost(self): self.bad("client", client=client(error="ConnectionResetError(54)", last=None))
    def test_no_client(self): self.bad("no client result", client=None)
    def test_garbage_client(self): self.bad("no client result", client="Traceback\nboom")
    def test_no_pause(self): self.bad("no pause", client=client(gaps=[]))
    def test_empty_serial(self): self.bad("step freeze-start seen 0", serial="")
    def test_each_step_must_be_seen_once(self):
        for l in SERIAL.splitlines(True):
            if "@@" in l:
                k = l.split("@@ ")[1].split()[0]; self.bad(f"step {k} seen 0", serial=SERIAL.replace(l, "")); self.bad(f"step {k} seen 2", serial=SERIAL + l)
    def test_restore_failed(self): self.bad("RESTORE-FAIL", serial=SERIAL + "107.6 @@ RESTORE-FAIL Error x\n")
    def test_aborted_before_the_jump(self): self.bad("ABORT", serial=SERIAL + "100.2 @@ ABORT dump Error y\n")
    def test_image_size(self):
        self.bad("image is 10 MiB", mb="1000"); self.bad("image is 10 MiB", mb="11"); self.bad("image is 200 MiB", serial=SERIAL.replace("10240", "204800"))
        self.assertEqual(self.row(mb="1000", mode="luo")["result"], "ok")
    def test_longest_gap_is_the_pause(self):
        r = self.row(client=client(gaps=[[90.0, 90.6], [100.12, 107.7]])); self.assertEqual((r["result"], r["pause_s"], r["reconnect_s"]), ("ok", "7.58", "0.2"))
    def test_host_load_is_kept(self):
        self.assertEqual(self.row()["host_load"], "12.50"); self.assertEqual(self.row(host="18:00:01 up 1 day, load average: 3.10, 2, 1\n")["host_load"], "3.10")
    def test_damaged_files_never_pass_or_crash(self):
        seed = random.randrange(1 << 30); r = random.Random(seed)
        for _ in range(12):
            s = SERIAL.splitlines(True); s.pop(r.choice([i for i, l in enumerate(s) if "@@" in l])); c = json.dumps(CLIENT); c = c[:r.randrange(len(c) - 1)]
            self.assertTrue(self.row(serial="".join(s))["result"].startswith("FAIL"), seed); self.assertTrue(self.row(client=c)["result"].startswith("FAIL"), seed)
unittest.main(argv=['test_phases.py'])
