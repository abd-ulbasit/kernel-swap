package boot

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestUnits(t *testing.T) {
	got := Units("/usr/local/bin/kernel-swap")
	if len(got) != 3 {
		t.Fatalf("%d units", len(got))
	}
	for name, text := range got {
		name = filepath.Base(name)
		want, err := os.ReadFile(filepath.Join("testdata", name))
		if err != nil {
			t.Fatal(err)
		}
		if text != string(want) {
			t.Errorf("%s:\n%s", name, text)
		}
	}
}

// systemd splits ExecStart on spaces and reads % as the start of a specifier.
func TestUnitsOddBinaryPath(t *testing.T) {
	text := Units("/opt/my tools/50%/kernel-swap")["kernel-swap-boot.service"]
	want := "ExecStart=\"/opt/my tools/50%%/kernel-swap\" boot\n"
	if !strings.Contains(text, want) {
		t.Fatalf("want %q in:\n%s", want, text)
	}
}
