package check

import (
	"context"
	"os"
	"strings"
	"testing"
)

func (w *world) volume(t *testing.T, destination, source string) {
	t.Helper()
	w.config(t, `"mounts":[`, `"mounts":[{"destination":"`+destination+`","type":"bind","source":"`+source+`"},`)
}

// CRIU refuses a file whose size changed, and the machine's logs grow after the save.
func TestOpenLogsOfTheMachine(t *testing.T) {
	type v = [2]string // destination, source
	for _, c := range []struct {
		name    string
		volumes []v
		open    string
		words   []string
	}{
		{"/var/log itself", []v{{"/host/log", "/var/log"}}, "/host/log/messages", []string{"it has /host/log/messages open, which is in the machine's /var/log and may go on growing", "container postgres"}},
		{"a folder below it", []v{{"/n", "/var/log/nginx"}}, "/n/access.log", []string{"/n/access.log"}},
		{"one file", []v{{"/m", "/var/log/messages"}}, "/m", []string{"it has /m open"}},
		{"/var", []v{{"/v", "/var"}}, "/v/log/messages", []string{"/v/log/messages"}},
		{"the whole machine", []v{{"/host", "/"}}, "/host/var/log/journal/1/system.journal", []string{"system.journal"}},
		{"a destination with a slash at its end", []v{{"/h/", "/"}}, "/h/var/log/messages", []string{"/h/var/log/messages"}},
		{"what k3s writes for pods", []v{{"/host/log", "/var/log"}}, "/host/log/pods/a/b/0.log", nil},
		{"what k3s writes for containers", []v{{"/host/log", "/var/log"}}, "/host/log/containers/a.log", nil},
		{"only a name like pods", []v{{"/host/log", "/var/log"}}, "/host/log/pods.log", []string{"pods.log"}},
		{"another folder", []v{{"/d", "/var/lib/app"}}, "/d/messages", nil},
		{"only a name like /var/log", []v{{"/d", "/var/logs"}}, "/d/messages", nil},
		{"only a name like the destination", []v{{"/host/log", "/var/log"}}, "/host/logs/messages", nil},
		{"its own file system", []v{{"/host/log", "/var/log"}}, "/var/log/messages", nil},
		{"another mount on top", []v{{"/host/log", "/var/log"}, {"/host/log/app", "/data"}}, "/host/log/app/x.log", nil},
		{"another mount on top, listed first", []v{{"/host/log/app", "/data"}, {"/host/log", "/var/log"}}, "/host/log/app/x.log", nil},
		{"a socket", []v{{"/host", "/"}}, "socket:[7]", nil},
	} {
		t.Run(c.name, func(t *testing.T) {
			w := newWorld(t)
			for i := len(c.volumes) - 1; i >= 0; i-- {
				w.volume(t, c.volumes[i][0], c.volumes[i][1])
			}
			w.open(t, 9176, "7", c.open)
			w.open(t, 9014, "7", c.open) // a second process with the same file is no second reason
			wantReason(t, w.judge(t), c.words)
		})
	}
}

func TestOpenLogsOfAProcessThatEnded(t *testing.T) {
	w := newWorld(t)
	w.process(t, 12000, 9014, "tail")
	if err := os.RemoveAll(w.l.Path("/proc/12000")); err != nil {
		t.Fatal(err)
	}
	wantReason(t, w.judge(t), nil)

	// A process that is there, with a list of files that cannot be read, is an error.
	w = newWorld(t)
	noWait(t, nil)
	_, c := w.postgres()
	if err := os.RemoveAll(w.l.Path("/proc/9176/fd")); err != nil {
		t.Fatal(err)
	}
	if _, err := openLogs(&hostMounts{}, w.l, c); err == nil || !strings.Contains(err.Error(), "9176") {
		t.Error(err)
	}
	if _, err := Pods(context.Background(), w.f, w.l, w.n); err == nil {
		t.Error("no error")
	}
}

// With a subPath config.json names the kubelet's own bind, and not the folder behind it.
func TestOpenLogsThroughASubPath(t *testing.T) {
	const place = "/var/lib/kubelet/pods/8e0cde0e-7c5b-4b61-8a5c-c1fc8c9dbb8e/volume-subpaths/logs/postgres/0"
	w := newWorld(t)
	w.bound(t, "/var/log", place)
	w.volume(t, "/logs", place)
	w.open(t, 9014, "7", "/logs/messages")
	wantReason(t, w.judge(t), []string{"it has /logs/messages open"})
}
