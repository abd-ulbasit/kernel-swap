package boot

import (
	"strings"
	"testing"
)

const id = "0123456789abcdef0123456789abcdef"
const ours = "kernelswap.id=" + id + " panic=10"

func TestCmdline(t *testing.T) {
	cases := map[string]struct{ in, want string }{
		"empty":                {"", ours},
		"plain":                {"root=/dev/vda1 ro", "root=/dev/vda1 ro " + ours},
		"spaces tabs newline":  {"  a   b\t\tc\n", "a b c " + ours},
		"quoted value":         {`a="x  y	z" b`, `a="x  y	z" b ` + ours},
		"quoted whole word":    {`"a=x y" b`, `"a=x y" b ` + ours},
		"boot image first":     {"BOOT_IMAGE=/vmlinuz-1 ro", "ro " + ours},
		"boot image last":      {"ro BOOT_IMAGE=(hd0,gpt2)/vmlinuz-1", "ro " + ours},
		"boot image quoted":    {`ro BOOT_IMAGE="/a b" rw`, "ro rw " + ours},
		"old id and panic":     {"panic=5 ro kernelswap.id=ffff panic=-1 x", "ro x " + ours},
		"quoted old words":     {`"panic=5" kernelswap.id="a b" ro`, "ro " + ours},
		"look alikes kept":     {"panic_on_warn=1 xpanic=1 oops=panic akernelswap.id=1", "panic_on_warn=1 xpanic=1 oops=panic akernelswap.id=1 " + ours},
		"words for init":       {"ro -- panic=5 single", "ro " + ours + " -- panic=5 single"},
		"our id after dashes":  {"ro -- kernelswap.id=ffff", "ro " + ours + " --"},
		"dashes with no words": {"--", ours + " --"},
	}
	for name, c := range cases {
		got, err := Cmdline(c.in, id)
		if err != nil || got != c.want {
			t.Errorf("%s: Cmdline(%q) = %q, %v; want %q", name, c.in, got, err, c.want)
		}
	}
}

func TestCmdlineErrors(t *testing.T) {
	for name, bad := range map[string]string{
		"empty": "", "short": id[:31], "long": id + "0", "not hex": "g" + id[1:], "upper": strings.ToUpper(id), "space": id[:31] + " ",
	} {
		if got, err := Cmdline("ro", bad); err == nil {
			t.Errorf("id %s: got %q", name, got)
		}
	}
	// Our words would land inside the open quote and the new kernel would never see them.
	if got, err := Cmdline(`ro a="open`, id); err == nil {
		t.Errorf("open quote: got %q", got)
	}
	if got, err := Cmdline("ro a\x00b", id); err == nil {
		t.Errorf("NUL: got %q", got)
	}
}

func TestCmdlineLimit(t *testing.T) {
	fits := strings.Repeat("a", 2047-len(ours)-1)
	got, err := Cmdline(fits, id)
	if err != nil || len(got) != 2047 {
		t.Fatalf("2047 bytes: len %d, %v", len(got), err)
	}
	if _, err := Cmdline(fits+"a", id); err == nil {
		t.Fatal("2048 bytes: want an error")
	}
}

func TestID(t *testing.T) {
	cases := map[string]string{
		"":                                    "",
		"ro quiet":                            "",
		"ro kernelswap.id=abc x\n":            "abc",
		`ro kernelswap.id="abc"`:              "abc",
		`"kernelswap.id=abc" ro`:              "abc",
		"kernelswap.id=a kernelswap.id=b":     "b",
		"xkernelswap.id=a kernelswap.idx=b":   "",
		`note="see kernelswap.id=a here" ro`:  "",
		"ro -- kernelswap.id=a":               "",
		"kernelswap.id=a -- kernelswap.id=b":  "a",
		"kernelswap.id ro":                    "",
		"BOOT_IMAGE=x\tkernelswap.id=abc\t\n": "abc",
	}
	for in, want := range cases {
		if got := ID(in); got != want {
			t.Errorf("ID(%q) = %q, want %q", in, got, want)
		}
	}
}

func FuzzCmdline(f *testing.F) {
	for _, s := range []string{"", "ro quiet", `a="b c" -- d`, "panic=1 BOOT_IMAGE=x kernelswap.id=2", `"`, `"--" x`, "a\n\tb"} {
		f.Add(s)
	}
	f.Fuzz(func(t *testing.T, current string) {
		once, err := Cmdline(current, id)
		if err != nil {
			return
		}
		if got := ID(once); got != id {
			t.Fatalf("ID(%q) = %q", once, got)
		}
		if len(once) > 2047 {
			t.Fatalf("too long: %d", len(once))
		}
		twice, err := Cmdline(once, id)
		if err != nil || twice != once {
			t.Fatalf("twice: %q then %q, %v", once, twice, err)
		}
	})
}
