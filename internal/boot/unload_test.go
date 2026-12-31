package boot

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/abd-ulbasit/kernel-swap/internal/run"
)

func TestUnload(t *testing.T) {
	f := &run.Fake{}
	if err := Unload(context.Background(), f); err != nil {
		t.Fatal(err)
	}
	if calls := f.Calls(); len(calls) != 1 || calls[0].Line() != "kexec -s -u" {
		t.Errorf("calls %q", calls)
	}
	f = &run.Fake{}
	boom := errors.New("boom")
	f.FailNth(1, boom)
	if err := Unload(context.Background(), f); !errors.Is(err, boom) {
		t.Error(err)
	}
}

// The words that carry the safety of the units, each in the unit that needs it.
func TestUnitSafetyLines(t *testing.T) {
	units := Units("/opt/my tools/ks")
	for name, lines := range map[string][]string{
		"k3s.service.d/kernel-swap.conf": {"[Service]", "ExecStartPre=-\"/opt/my tools/ks\" discard"},
		"kernel-swap-hold.service":       {"After=nftables.service firewalld.service"},
		"kernel-swap-boot.service":       {"ExecStopPost=-\"/opt/my tools/ks\" hold off", "TimeoutStartSec=1800"},
	} {
		for _, line := range lines {
			if !strings.Contains("\n"+units[name], "\n"+line+"\n") {
				t.Errorf("%s: no line %q in:\n%s", name, line, units[name])
			}
		}
	}
}
