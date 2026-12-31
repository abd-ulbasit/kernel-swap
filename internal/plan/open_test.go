package plan

import (
	"bytes"
	"encoding/json"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// rewrite changes one top-level value of plan.json.
func rewrite(t *testing.T, dir, key string, value any) {
	t.Helper()
	path := filepath.Join(dir, "plan.json")
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	m := map[string]any{}
	if err := json.NewDecoder(bytes.NewReader(data)).Decode(&m); err != nil {
		t.Fatal(err)
	}
	m[key] = value
	data, _ = json.Marshal(m)
	put(t, path, string(withChecksum(data)))
}

func TestOpenErrors(t *testing.T) {
	half := func(t *testing.T, dir string) {
		path := filepath.Join(dir, "plan.json")
		data, _ := os.ReadFile(path)
		put(t, path, string(data[:len(data)/2]))
	}
	other := strings.Replace(cmdline, testID, strings.Repeat("f", 32), 1)
	halfID := strings.Replace(cmdline, testID, testID[:16]+strings.Repeat("0", 16), 1)
	cases := []struct {
		name            string
		spoil           func(t *testing.T, dir string)
		cmdline, kernel string
		want            error
		says            string
	}{
		{name: "no folder", spoil: func(t *testing.T, dir string) { os.RemoveAll(dir) }, want: ErrNone},
		{name: "no plan", spoil: func(t *testing.T, dir string) { os.Remove(filepath.Join(dir, "plan.json")) }, want: ErrNone},
		{name: "no ID", cmdline: "ro quiet", want: ErrNoID},
		{name: "other ID", cmdline: other, want: ErrWrongID},
		{name: "ID with the same first half", cmdline: halfID, want: ErrWrongID},
		{name: "other kernel", kernel: "7.2-old", want: ErrWrongKernel},
		{name: "used", spoil: func(t *testing.T, dir string) { put(t, filepath.Join(dir, "used"), "") }, want: ErrUsed},
		{name: "done", spoil: func(t *testing.T, dir string) { put(t, filepath.Join(dir, "done"), "") }, want: ErrUsed},
		{name: "changed byte", spoil: func(t *testing.T, dir string) { put(t, filepath.Join(dir, "pages-1.img"), "memory of onf") }, want: ErrDamaged, says: "pages-1.img"},
		{name: "longer file", spoil: func(t *testing.T, dir string) { put(t, filepath.Join(dir, "empty.img"), "x") }, want: ErrDamaged, says: "empty.img"},
		{name: "wrong size in the plan", spoil: func(t *testing.T, dir string) {
			rewrite(t, dir, "Files", map[string]File{"empty.img": {Size: 1}})
			for _, f := range []string{".kernel-swap", "c1", "pages-1.img"} {
				os.RemoveAll(filepath.Join(dir, f))
			}
		}, want: ErrDamaged, says: "empty.img"},
		{name: "missing file", spoil: func(t *testing.T, dir string) { os.Remove(filepath.Join(dir, "c1", "core-7.img")) }, want: ErrDamaged, says: "c1/core-7.img"},
		{name: "missing empty file", spoil: func(t *testing.T, dir string) { os.Remove(filepath.Join(dir, "empty.img")) }, want: ErrDamaged, says: "empty.img"},
		{name: "extra file", spoil: func(t *testing.T, dir string) { put(t, filepath.Join(dir, "c1", "extra.img"), "") }, want: ErrDamaged, says: "c1/extra.img"},
		{name: "symlink added", spoil: func(t *testing.T, dir string) { os.Symlink("pages-1.img", filepath.Join(dir, "zz")) }, want: ErrDamaged, says: "zz"},
		{name: "cut plan", spoil: half, want: ErrDamaged, says: "plan.json"},
		{name: "plan cut by one byte", spoil: func(t *testing.T, dir string) {
			path := filepath.Join(dir, "plan.json")
			data, _ := os.ReadFile(path)
			put(t, path, string(data[:len(data)-1]))
		}, want: ErrDamaged, says: "plan.json"},
		{name: "unknown version", spoil: func(t *testing.T, dir string) { rewrite(t, dir, "Version", 2) }, want: ErrDamaged, says: "version 2"},
		{name: "unknown field", spoil: func(t *testing.T, dir string) { rewrite(t, dir, "Extra", 1) }, want: ErrDamaged, says: "Extra"},
		{name: "plan is a folder", spoil: func(t *testing.T, dir string) {
			os.Remove(filepath.Join(dir, "plan.json"))
			os.Mkdir(filepath.Join(dir, "plan.json"), 0o700)
		}, want: ErrDamaged},

		// Order of the checks: with two faults the earlier one is reported.
		{name: "none before no ID", spoil: func(t *testing.T, dir string) { os.Remove(filepath.Join(dir, "plan.json")) }, cmdline: "ro", want: ErrNone},
		{name: "no ID before damaged", spoil: half, cmdline: "ro", want: ErrNoID},
		{name: "ID before kernel", cmdline: other, kernel: "x", want: ErrWrongID},
		{name: "kernel before used", spoil: func(t *testing.T, dir string) { put(t, filepath.Join(dir, "used"), "") }, kernel: "x", want: ErrWrongKernel},
		{name: "used before damaged", spoil: func(t *testing.T, dir string) {
			put(t, filepath.Join(dir, "used"), "")
			os.Remove(filepath.Join(dir, "pages-1.img"))
		}, want: ErrUsed},
	}
	for _, c := range cases {
		dir := sealed(t)
		if c.spoil != nil {
			c.spoil(t, dir)
		}
		if c.cmdline == "" {
			c.cmdline = cmdline
		}
		if c.kernel == "" {
			c.kernel = kernel
		}
		p, err := Open(dir, c.cmdline, c.kernel)
		if p != nil || !errors.Is(err, c.want) || !strings.Contains(err.Error(), c.says) {
			t.Errorf("%s: plan %v, err %v", c.name, p != nil, err)
		}
	}
}

// Every byte of plan.json counts, the checksum line included.
func TestChangedByteInPlan(t *testing.T) {
	dir := sealed(t)
	path := filepath.Join(dir, "plan.json")
	good, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	for i := range good {
		for _, bits := range []byte{0x01, 0x20} { // 0x20 changes the case of a letter, which JSON keys forgive
			bad := bytes.Clone(good)
			bad[i] ^= bits
			put(t, path, string(bad))
			if p, err := open(dir); p != nil || !errors.Is(err, ErrDamaged) {
				t.Fatalf("byte %d, %q to %q: %v", i, good[i], bad[i], err)
			}
		}
	}
}

func FuzzFlippedByte(f *testing.F) {
	dir := sealed(f)
	path := filepath.Join(dir, "plan.json")
	good, err := os.ReadFile(path)
	if err != nil {
		f.Fatal(err)
	}
	if _, err := open(dir); err != nil {
		f.Fatal(err)
	}
	f.Add(uint(0), byte(1))
	f.Add(uint(len(good)-1), byte(0x20))
	f.Add(uint(len(good)/2), byte(0xff))
	f.Fuzz(func(t *testing.T, at uint, bits byte) {
		if bits == 0 {
			return
		}
		bad := bytes.Clone(good)
		bad[at%uint(len(bad))] ^= bits
		put(t, path, string(bad))
		if p, err := open(dir); p != nil || !errors.Is(err, ErrDamaged) {
			t.Fatalf("byte %d changed by %#x: %v", at%uint(len(bad)), bits, err)
		}
	})
}

// The checksum would stop almost every made-up input, so each one is also tried with a right one.
func FuzzParse(f *testing.F) {
	good, _ := json.Marshal(&Plan{Version: 1, ID: testID, To: kernel, Files: map[string]File{"a/b": {Size: 1, CRC: 2}}})
	f.Add(good)
	f.Add(good[:len(good)/2])
	for _, name := range []string{"/etc/passwd", "../x", "a/../../x", "", ".", "a//b", "plan.json", "used"} {
		bad, _ := json.Marshal(&Plan{Version: 1, ID: testID, Files: map[string]File{name: {}}})
		f.Add(bad)
	}
	f.Add([]byte(`{"Version":1,"ID":"ABC"}`))
	f.Add([]byte(`null`))
	f.Fuzz(func(t *testing.T, data []byte) {
		for _, input := range [][]byte{data, withChecksum(bytes.Clone(data))} {
			p, err := parse(input)
			if err != nil {
				if p != nil {
					t.Fatal("a plan and an error")
				}
				continue
			}
			if len(p.ID) != 32 || strings.Trim(p.ID, "0123456789abcdef") != "" {
				t.Fatalf("ID %q", p.ID)
			}
			for name := range p.Files {
				if name == "" || filepath.IsAbs(name) || !filepath.IsLocal(name) || !fs.ValidPath(name) ||
					strings.Contains("/"+name+"/", "/../") {
					t.Fatalf("file name %q", name)
				}
			}
		}
	})
}
