package save

import (
	"strings"
	"testing"
)

func FuzzKeptEntries(f *testing.F) {
	f.Add(conntrack)
	f.Add("-A -p tcp -g\n-n --reply-port-src")
	f.Add("-p tcp -g x --state ESTABLISHED -s ::1 -d 10.42.0.1 --reply-port-dst 1")
	f.Fuzz(func(t *testing.T, text string) {
		out, err := keptEntries(text, []string{"10.42.0.1/24"})
		if err != nil {
			t.Fatal(err)
		}
		if strings.Count(out, "\n") > strings.Count(text, "\n")+1 {
			t.Fatalf("more entries than came in: %q", out)
		}
	})
}

// State and config files come from containerd and runc: odd ones are an error, never a crash.
func FuzzFixDestinations(f *testing.F) {
	rootfs := f.TempDir()
	f.Add([]byte(`{"mounts":[{"destination":"/var/run/x"}]}`))
	f.Add([]byte(`{"mounts":[{"destination":"../../.."}, 1]}`))
	f.Add([]byte(`{"mounts":null}`))
	f.Fuzz(func(t *testing.T, data []byte) {
		config, err := ReadJSON(data)
		if err != nil {
			return
		}
		if _, err := FixDestinations(config["mounts"], rootfs); err != nil {
			return
		}
		if _, err := WriteJSON(config); err != nil {
			t.Fatal(err)
		}
	})
}
