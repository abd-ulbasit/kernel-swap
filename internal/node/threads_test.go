package node

import (
	"os"
	"path/filepath"
	"slices"
	"testing"
)

func threadStatus(pid, inPod, cpus string) string {
	return "Name:\tx\nPid:\t" + pid + "\nPPid:\t1\nNSpid:\t" + pid + "\t" + inPod + "\nCpus_allowed:\tf\nCpus_allowed_list:\t" + cpus + "\n"
}

func TestThreads(t *testing.T) {
	l := Layout{Root: t.TempDir()}
	write := func(name, text string) {
		t.Helper()
		if err := os.MkdirAll(filepath.Dir(l.Path(name)), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(l.Path(name), []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	write("/sys/fs/cgroup/a/cgroup.procs", "50\n60\n70\n") // 70 has just ended
	write("/proc/50/task/50/status", threadStatus("50", "1", "0-3"))
	write("/proc/50/task/51/status", threadStatus("51", "7\t2", "2"))
	write("/proc/60/task/60/status", threadStatus("60", "9", "0-3"))
	got, err := Threads(l, "a")
	want := []Thread{{50, "1", "0-3"}, {51, "7.2", "2"}, {60, "9", "0-3"}}
	if err != nil || !slices.Equal(got, want) {
		t.Errorf("%v %v", got, err)
	}
	for name, text := range map[string]string{
		"a thread that is in no pod": "Pid:\t60\nNSpid:\t60\nCpus_allowed_list:\t0\n",
		"no list of CPUs":            "Pid:\t60\nNSpid:\t60\t1\n",
		"no number":                  "NSpid:\t60\t1\nCpus_allowed_list:\t0\n",
	} {
		write("/proc/60/task/60/status", text)
		if _, err := Threads(l, "a"); err == nil {
			t.Errorf("%s, and no error", name)
		}
	}
}

func FuzzParseThread(f *testing.F) {
	f.Add([]byte(threadStatus("50", "1", "0-3")))
	f.Add([]byte("NSpid:\t1\nPid:\t\n"))
	f.Fuzz(func(t *testing.T, data []byte) {
		got, err := parseThread(data)
		if (err == nil) != (got.TID != 0 && got.InPod != "" && got.CPUs != "") {
			t.Errorf("%+v %v", got, err)
		}
	})
}
