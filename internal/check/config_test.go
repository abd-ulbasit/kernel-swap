package check

import (
	"os"
	"path/filepath"
	"testing"
)

// The lines of two real Fedora configs. A made-up option name is in neither, so it cannot pass.
func TestRequiredOptionsAreInRealKernels(t *testing.T) {
	files, err := filepath.Glob("testdata/config-*")
	if err != nil || len(files) != 2 {
		t.Fatalf("real configs: %q, %v", files, err)
	}
	w := newWorld(t)
	for _, file := range files {
		data, err := os.ReadFile(file)
		if err != nil {
			t.Fatal(err)
		}
		release := filepath.Base(file)[len("config-"):]
		w.write(t, "boot/config-"+release, string(data))
		w.write(t, "boot/vmlinuz-"+release, "k")
		w.write(t, "boot/initramfs-"+release+".img", "i")
		for _, reason := range kernelReasons(w.l, release) {
			t.Error(reason)
		}
	}
}
