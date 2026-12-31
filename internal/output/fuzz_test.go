package output

import (
	"os"
	"testing"
)

// Whatever a program prints, the same bytes must wait after the swap, and in one taken back.
func FuzzKeepAndPutBack(f *testing.F) {
	f.Add([]byte("line\n"))
	f.Add([]byte{0, 255, '\r', 0})
	f.Fuzz(func(t *testing.T, text []byte) {
		if len(text) >= surelyNotFull {
			t.Skip("a longer one waits for the shim each time")
		}
		x, shim := newFixture(t)
		shim.Write(text)
		if err := Keep(x.pipe, x.file); err != nil {
			t.Fatal(err)
		}
		if got := waiting(t, x.pipe); got != string(text) {
			t.Fatalf("left %q of %q", got, text)
		}
		if err := PutBack(x.pipe, x.file); err != nil {
			t.Fatal(err)
		}
		if got := waiting(t, x.pipe); got != string(text) {
			t.Fatalf("put back %q of %q", got, text)
		}
		os.Remove(x.file)
	})
}
