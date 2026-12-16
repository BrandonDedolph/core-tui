package ui

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestCleanHostileTags(t *testing.T) {
	cases := map[string]string{
		"Album\x1b[2J":                             "Album", // a whole CSI goes, not just the ESC
		"Track\x1b]52;c;aGk=\x07 One":              "Track One",
		"\x1b]8;;http://x\x1b\\link\x1b]8;;\x1b\\": "link", // OSC 8 hyperlink
		"evil‮gpj.exe":                             "evilgpj.exe",
		"two\nlines\rhere":                         "twolineshere",
		"a b":                                      "ab",
		"tab\there":                                "tab here",
		"bad\xffutf8":                              "badutf8",
		"c1\u009b2J":                               "c12J",
		"Björk — Homogenic":                        "Björk — Homogenic",
	}
	for in, want := range cases {
		if got := Clean(in, 0); got != want {
			t.Errorf("Clean(%q) = %q, want %q", in, got, want)
		}
		if strings.ContainsAny(Clean(in, 0), "\x1b\x07\n\r") {
			t.Errorf("Clean(%q) left a control character", in)
		}
	}
	if got := Clean("abcdef", 4); got != "abc…" {
		t.Errorf("Clean max: %q", got)
	}
}

func TestFitting(t *testing.T) {
	red := "\x1b[31mhello world\x1b[0m"
	if w := Width(FitCell(red, 5)); w != 5 {
		t.Errorf("FitCell width %d", w)
	}
	if w := Width(FitCell("ab", 5)); w != 5 {
		t.Errorf("FitCell pad width %d", w)
	}
	if got := Truncate("abcdef", 4); got != "abc…" {
		t.Errorf("Truncate %q", got)
	}
	if got := Truncate("ab", 4); got != "ab" {
		t.Errorf("Truncate short %q", got)
	}
	if got := Truncate("abc", 1); got != "…" {
		t.Errorf("Truncate 1 %q", got)
	}
	if Truncate("abc", 0) != "" || FitCell("abc", -1) != "" {
		t.Error("zero widths")
	}
	if got := Truncate(red, 6); Width(got) != 6 || !strings.HasSuffix(stripANSI(got), "…") {
		t.Errorf("Truncate styled %q", got)
	}
	if got := Rjust("7", 3); got != "  7" {
		t.Errorf("Rjust %q", got)
	}
	if got := Spread("ab", "cd", 7); got != "ab   cd" {
		t.Errorf("Spread %q", got)
	}
	if got := Spread("abcdef", "xyz", 5); got != "abcde" {
		t.Errorf("Spread overflow keeps left: %q", got)
	}
	for _, l := range Clip([]string{"日本語のテキスト", red, "ok"}, 5) {
		if Width(l) > 5 {
			t.Errorf("Clip left %q at %d", l, Width(l))
		}
	}
	if got := Pad([]string{"a"}, 3); len(got) != 3 {
		t.Errorf("Pad %d", len(got))
	}
	if got := Pad([]string{"a", "b", "c"}, 1); len(got) != 1 {
		t.Errorf("Pad cut %d", len(got))
	}
}

func TestWrapCarriesColour(t *testing.T) {
	s := "\x1b[31mone two three four five six\x1b[0m"
	lines := Wrap(s, 9)
	if len(lines) < 3 {
		t.Fatalf("Wrap: %q", lines)
	}
	for i, l := range lines {
		if Width(l) > 9 {
			t.Errorf("line %d too wide: %q", i, l)
		}
		if !strings.HasPrefix(l, "\x1b[31m") {
			t.Errorf("line %d lost its colour: %q", i, l)
		}
	}
	if got := Wrap("abcdefghijkl", 5); len(got) != 3 {
		t.Errorf("a long word is broken: %q", got)
	}
}

func TestHuman(t *testing.T) {
	if HumanBytes(1536) != "1.5 KiB" || HumanBytes(80<<30) != "80.0 GiB" || HumanBytes(12) != "12 B" {
		t.Error(HumanBytes(1536), HumanBytes(80<<30))
	}
	if HumanDur(42*time.Second) != "42s" || HumanDur(90*time.Second) != "1m 30s" || HumanDur(3*time.Hour) != "3h 00m" {
		t.Error(HumanDur(90*time.Second), HumanDur(3*time.Hour))
	}
}

func TestLoadTheme(t *testing.T) {
	dir := t.TempDir()
	if got := LoadTheme(filepath.Join(dir, "missing.toml")); got != ANSI {
		t.Errorf("no file: %+v", got)
	}
	if got := LoadTheme(dir); got != ANSI {
		t.Errorf("a directory: %+v", got)
	}
	p := filepath.Join(dir, "colors.toml")
	os.WriteFile(p, []byte("accent = \"#112233\"\n# comment\nforeground=\"#AABBCC\"\nred = \"not a colour\"\n"), 0o644)
	got := LoadTheme(p)
	if got.Accent != "#112233" || got.Fg != "#AABBCC" {
		t.Errorf("read: %+v", got)
	}
	if got.Red != TokyoNight.Red || got.Bg != TokyoNight.Bg {
		t.Errorf("missing keys fall back to Tokyo Night: %+v", got)
	}
}

func stripANSI(s string) string { return Clean(s, 0) }
