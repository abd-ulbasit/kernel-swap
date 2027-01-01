package plan

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// Seal and Destroy do not follow a link. If Create did, all pods would be paused for nothing, and their
// memory would stay on that disk.
func TestTheFolderMayNotBeALink(t *testing.T) {
	there := t.TempDir()
	link := filepath.Join(t.TempDir(), "kernel-swap")
	if err := os.Symlink(there, link); err != nil {
		t.Fatal(err)
	}
	if err := Create(link); err == nil || !strings.Contains(err.Error(), "not a link") {
		t.Errorf("got %v", err)
	}
	if entries, err := os.ReadDir(there); err != nil || len(entries) > 0 {
		t.Errorf("wrote %v, %v", entries, err)
	}
	for dir, good := range map[string]bool{link: false, there: true, filepath.Join(there, "new"): true} {
		if why := Real(dir); (why == "") != good {
			t.Errorf("%s: %q", dir, why)
		}
	}
}
