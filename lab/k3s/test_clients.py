# Does the client notice when nobody answers? And does its second connection leave the counter of the first alone?
import importlib.util, os, socket, subprocess, sys, threading, time, unittest
H = os.path.dirname(os.path.abspath(__file__)); spec = importlib.util.spec_from_file_location("clients", os.path.join(H, "clients.py")); clients = importlib.util.module_from_spec(spec); spec.loader.exec_module(clients)
# macOS has no sched_getaffinity, and the program answers with its number of CPUs.
START = "import os, runpy, sys; os.sched_getaffinity = getattr(os, 'sched_getaffinity', lambda _: {0}); sys.argv = sys.argv[1:]; runpy.run_path(sys.argv[0], run_name='__main__')"
class Relay:
    "Accepts every connection and then closes it, or says nothing: what a relay does when the machine behind it is away."
    def __init__(self, silent): self.s = socket.create_server(("127.0.0.1", 0)); self.port = self.s.getsockname()[1]; self.silent, self.kept = silent, []; threading.Thread(target=self.run, daemon=True).start()
    def run(self):
        while True:
            try: c, _ = self.s.accept()
            except OSError: return
            self.kept.append(c) if self.silent else c.close()
class Test(unittest.TestCase):
    def test_a_relay_is_no_answer(self):
        for silent in (False, True):
            r = Relay(silent)
            for app in clients.APPS:
                with self.subTest(app, silent=silent):
                    clients.PORTS[app] = r.port
                    with self.assertRaises(Exception): clients.hello("127.0.0.1", app)
            r.s.close()
    def test_second_connection_leaves_the_counter(self):
        s = socket.create_server(("127.0.0.1", 0)); port = s.getsockname()[1]; s.close()
        p = subprocess.Popen([sys.executable, "-I", "-c", START, os.path.join(H, "../guest/holder.py"), str(port), "1"], stdout=subprocess.PIPE)
        try:
            p.stdout.readline(); clients.PORTS["memory"] = port; ask = clients.memory("127.0.0.1", 5)
            a = ask(); clients.hello("127.0.0.1", "memory"); b = ask(); self.assertEqual((b[0], b[1]), (a[0] + 1, a[1])); self.assertEqual(ask.check(), "crc-ok")
        finally: p.kill(); p.wait(); p.stdout.close()
if __name__ == "__main__": unittest.main()
