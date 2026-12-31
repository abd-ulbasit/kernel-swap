package check

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/abd-ulbasit/kernel-swap/internal/node"
	"github.com/abd-ulbasit/kernel-swap/internal/run"
)

const testdata = "../node/testdata"

type world struct {
	l node.Layout
	n node.Node
	f *run.Fake
}

func newWorld(t *testing.T) *world {
	t.Helper()
	w := &world{l: node.Layout{Root: t.TempDir()}, f: &run.Fake{}}
	if err := os.CopyFS(w.l.Root, os.DirFS(testdata+"/tree")); err != nil {
		t.Fatal(err)
	}
	n, err := node.Read(w.l)
	if err != nil {
		t.Fatal(err)
	}
	w.n = n
	for _, p := range n.Pods {
		data, err := os.ReadFile(testdata + "/cmd/ss-mptcp." + filepath.Base(p.NetNS) + ".txt")
		if err != nil {
			t.Fatal(err)
		}
		w.f.Answer("nsenter --net="+p.NetNS+" ss -H -O -t -a -n -i -M", data, nil)
	}
	return w
}

func (w *world) write(t *testing.T, path, text string) {
	t.Helper()
	full := filepath.Join(w.l.Root, path)
	if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(full, []byte(text), 0o644); err != nil {
		t.Fatal(err)
	}
}

// postgres is the second pod, and its container the second of the pod.
func (w *world) postgres() (node.Pod, node.Container) { return w.n.Pods[1], w.n.Pods[1].Containers[1] }

// config changes the postgres container's config.json.
func (w *world) config(t *testing.T, old, new string) {
	t.Helper()
	_, c := w.postgres()
	path := filepath.Join(c.Bundle, "config.json")
	data, err := os.ReadFile(path)
	if err != nil || !strings.Contains(string(data), old) {
		t.Fatalf("%q not in %s: %v", old, path, err)
	}
	if err := os.WriteFile(path, []byte(strings.Replace(string(data), old, new, 1)), 0o644); err != nil {
		t.Fatal(err)
	}
}

func (w *world) pods(t *testing.T) []Verdict {
	t.Helper()
	v, err := Pods(context.Background(), w.f, w.l, w.n)
	if err != nil {
		t.Fatal(err)
	}
	return v
}

func TestRealNodeWillSurvive(t *testing.T) {
	w := newWorld(t)
	v := w.pods(t)
	if len(v) != 8 || v[1].Pod != "default/postgres-0" {
		t.Fatalf("verdicts: %+v", v)
	}
	for _, one := range v {
		if len(one.Reasons) != 0 {
			t.Errorf("%s: %q", one.Pod, one.Reasons)
		}
	}
}

const (
	allowList = `"devices":[{"allow":false,"access":"rwm"}`
	linux     = `"linux":{`
)

func TestPodReasons(t *testing.T) {
	ssCommand := func(w *world) string {
		p, _ := w.postgres()
		return "nsenter --net=" + p.NetNS + " ss -H -O -t -a -n -i -M"
	}
	mount := func(line string) func(*testing.T, *world) {
		return func(t *testing.T, w *world) {
			data, err := os.ReadFile(w.l.Path("/proc/9014/mountinfo"))
			if err != nil {
				t.Fatal(err)
			}
			w.write(t, "proc/9014/mountinfo", string(data)+line+"\n")
		}
	}
	config := func(old, new string) func(*testing.T, *world) {
		return func(t *testing.T, w *world) { w.config(t, old, new) }
	}
	cases := []struct {
		name  string
		plant func(*testing.T, *world)
		words []string // nil: the pod still survives
	}{
		{"host network", func(t *testing.T, w *world) { w.n.Pods[1].HostNetwork, w.n.Pods[1].NetNS = true, "" }, []string{"host's network"}},
		{"multipath TCP", func(t *testing.T, w *world) {
			w.f.Answer(ssCommand(w), []byte("tcp LISTEN 0 1 *:80 *:*\nmptcp LISTEN 0 4096 *:8080 *:*\n"), nil)
		}, []string{"*:8080", "multipath TCP", "GODEBUG=multipathtcp=0", "Go"}},
		{"multipath connection, no listener", func(t *testing.T, w *world) {
			w.f.Answer(ssCommand(w), []byte("mptcp ESTAB 0 0 a:1 b:2\n"), nil)
		}, nil},
		{"host device", config(linux, linux+`"devices":[{"path":"/dev/null","type":"c","major":1,"minor":3},{"path":"/dev/kvm","type":"c","major":10,"minor":232}],`),
			[]string{"/dev/kvm", "postgres"}},
		{"usual devices", config(allowList, allowList+`,{"allow":true,"type":"c","major":1,"minor":3,"access":"rwm"},{"allow":true,"type":"c","major":136,"access":"rwm"},{"allow":true,"type":"c","access":"m"}`), nil},
		{"allowed device", config(allowList, allowList+`,{"allow":true,"type":"c","major":10,"minor":232,"access":"rwm"}`), []string{"c 10:232", "postgres"}},
		{"every device", config(allowList, allowList+`,{"allow":true,"access":"rwm"}`), []string{"every device", "postgres"}},
		{"nfs", mount("9 9 0:9 / /data rw - nfs4 srv:/x rw"), []string{"/data", "nfs4", "postgres"}},
		{"fuse", mount("9 9 0:9 / /bucket rw - fuse.s3fs s3fs rw"), []string{"/bucket", "fuse.s3fs"}},
		{"cifs", mount("9 9 0:9 / /share rw - cifs //s/x rw"), []string{"/share", "cifs"}},
		{"ceph", mount("9 9 0:9 / /c rw - ceph x rw"), []string{"ceph"}},
		{"9p", mount("9 9 0:9 / /p rw - 9p x rw"), []string{"9p"}},
		{"fusectl is no volume", mount("9 9 0:9 / /sys/fs/fuse/connections rw - fusectl fusectl rw"), nil},
		{"user namespace", config(`"namespaces":[`, `"namespaces":[{"type":"user"},`), []string{"user namespace", "postgres", "not tested"}},
		{"NVIDIA", config(`"annotations":{`, `"annotations":{"nvidia.com/gpu":"0",`), []string{"nvidia.com/gpu", "postgres"}},
		{"CDI", config(`"annotations":{`, `"annotations":{"cdi.k8s.io/x":"y",`), []string{"cdi.k8s.io/x"}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			w := newWorld(t)
			c.plant(t, w)
			for i, v := range w.pods(t) {
				switch {
				case i != 1 && len(v.Reasons) != 0:
					t.Errorf("%s: %q", v.Pod, v.Reasons)
				case i == 1 && c.words == nil && len(v.Reasons) != 0:
					t.Errorf("reasons: %q", v.Reasons)
				case i == 1 && c.words != nil && len(v.Reasons) != 1:
					t.Errorf("want one reason: %q", v.Reasons)
				case i == 1:
					for _, word := range c.words {
						if !strings.Contains(v.Reasons[0], word) {
							t.Errorf("%q does not say %q", v.Reasons[0], word)
						}
					}
				}
			}
		})
	}
}

func TestPodsFailsWhenItCannotLook(t *testing.T) {
	for name, harm := range map[string]func(*testing.T, *world){
		"ss": func(_ *testing.T, w *world) { w.f.FailNth(2, errors.New("no ss")) },
		"ss output": func(_ *testing.T, w *world) {
			w.f.Answer("nsenter", []byte("what is this\n"), nil)
			w.n.Pods[1].NetNS = "x"
		},
		"config": func(t *testing.T, w *world) { w.config(t, "{", "[") },
		"mounts": func(_ *testing.T, w *world) { os.Remove(w.l.Path("/proc/9014/mountinfo")) },
	} {
		w := newWorld(t)
		harm(t, w)
		if _, err := Pods(context.Background(), w.f, w.l, w.n); err == nil || !strings.Contains(err.Error(), "default/") {
			t.Errorf("%s: %v", name, err)
		}
	}
}

func FuzzSpec(f *testing.F) {
	f.Add([]byte(`{"linux":{"devices":[{"path":"/dev/x"}],"resources":{"devices":[{"allow":true}]},"namespaces":[{"type":"user"}]},"annotations":{"a":"b"}}`))
	f.Fuzz(func(t *testing.T, data []byte) { specReasons("c", data) })
}

func FuzzMultipath(f *testing.F) {
	f.Add([]byte("mptcp LISTEN 0 4096 *:8080 *:*\n"))
	f.Fuzz(func(t *testing.T, data []byte) { multipathListeners(data) })
}

func FuzzVersion(f *testing.F) {
	f.Add("Version: 4.3\nGitID: v4.3\n")
	f.Fuzz(func(t *testing.T, s string) { criuVersion(s) })
}
