package boot

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestUnits(t *testing.T) {
	got := Units()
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

// The hold unit runs so early that other disks may be missing still. Without the program nobody
// would hold the traffic, and nobody would say so.
func TestBothUnitsWaitForTheProgram(t *testing.T) {
	for _, name := range []string{"kernel-swap-hold.service", "kernel-swap-boot.service"} {
		text := Units()[name]
		if !strings.Contains(text, "ExecStart="+Program+" ") || !strings.Contains(text, "RequiresMountsFor=/var/lib/kernel-swap "+filepath.Dir(Program)+"\n") {
			t.Errorf("%s:\n%s", name, text)
		}
	}
}

// The shims are children of the boot unit and keep its limits. A container that starts again later
// gets them from its shim. These are the lines that k3s's installer writes for its own unit.
func TestTheShimsGetTheLimitsOfK3s(t *testing.T) {
	text := Units()["kernel-swap-boot.service"]
	for _, line := range []string{"LimitNOFILE=1048576", "LimitNPROC=infinity", "LimitCORE=infinity", "TasksMax=infinity", "Delegate=yes"} {
		if !strings.Contains(text, "\n"+line+"\n") {
			t.Errorf("no %s", line)
		}
	}
}
