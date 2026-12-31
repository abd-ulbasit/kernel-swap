package firewall

import (
	"strings"
	"testing"
)

// Only a rule that uses the nfacct match is left out. The word may be part of a name.
func TestRulesThatOnlyNameNfacctStay(t *testing.T) {
	const save = "*filter\n-A nfacct-log -m comment --comment \"was nfacct\" -j ACCEPT\nCOMMIT\n"
	if got, err := tidy(save); err != nil || got != save {
		t.Errorf("%q %v", got, err)
	}
}

// CRIU's tables are "CRIU-<number>". Another table that starts alike is somebody's own.
func TestOnlyTheTablesOfCRIUAreNotForeign(t *testing.T) {
	got := foreign(t, made+`,{"table":{"family":"inet","name":"CRIUshield"}}`)
	if !strings.Contains(got, "CRIUshield") {
		t.Errorf("%q", got)
	}
}
