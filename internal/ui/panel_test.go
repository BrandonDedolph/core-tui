package ui

import (
	"strings"
	"testing"
)

func TestPanelAndBox(t *testing.T) {
	st := NewStyles(ANSI)
	for _, w := range []int{1, 4, 5, 6, 10, 40} {
		for _, h := range []int{0, 1, 2, 3, 8} {
			p := st.Panel("A rather long title", []string{"one", strings.Repeat("x", 100)}, w, h, w%2 == 0)
			if len(p) != h {
				t.Errorf("%dx%d panel is %d tall", w, h, len(p))
			}
			for _, l := range p {
				if Width(l) != w && h >= 2 && w >= 5 {
					t.Errorf("%dx%d panel line %d wide: %q", w, h, Width(l), l)
				}
			}
		}
	}
	p := st.Panel("Library", []string{"hi"}, 20, 4, true)
	if !strings.HasPrefix(p[0], "╭─ Library ") || !strings.HasSuffix(p[0], "╮") || !strings.HasPrefix(p[3], "╰") {
		t.Errorf("panel frame:\n%s", strings.Join(p, "\n"))
	}
}

func TestOverlayAt(t *testing.T) {
	bg := []string{"header", "aaaaaaaaaa", "bbbbbbbbbb", "cccccccccc"}
	out := OverlayAt(bg, []string{"XX", "YY"}, 10, 5, 1)
	if len(out) != 5 {
		t.Fatalf("%d lines", len(out))
	}
	if out[0] != "header    " || stripANSI(out[1]) != "aaaaXXaaaa" || stripANSI(out[2]) != "bbbbYYbbbb" {
		t.Errorf("overlay:\n%s", strings.Join(out, "\n"))
	}
	for _, l := range OverlayAt(bg, []string{strings.Repeat("Z", 30)}, 10, 3, -1) {
		if Width(l) != 10 {
			t.Errorf("overlay width %d: %q", Width(l), l)
		}
	}
	d := NewStyles(ANSI).Dimmed([]string{"\x1b[1mkeep\x1b[0m", "\x1b[31mgrey\x1b[0m"}, 1)
	if d[0] != "\x1b[1mkeep\x1b[0m" || strings.Contains(d[1], "\x1b[31m") {
		t.Errorf("Dimmed: %q", d)
	}
}

func TestPopupLayout(t *testing.T) {
	if p := PopupLayout(89, 40, 3); !p.Bare || p.InnerW != 89 || p.InnerH != 39 {
		t.Errorf("narrow is bare: %+v", p)
	}
	if p := PopupLayout(100, 25, 3); !p.Bare {
		t.Errorf("short is bare: %+v", p)
	}
	if p := PopupLayout(100, 30, 3); p.Bare || p.OuterW != 100 || p.InnerW != 96 || p.OuterH != 26 {
		t.Errorf("framed, full width: %+v", p)
	}
	if p := PopupLayout(120, 30, 3); p.OuterW != 114 {
		t.Errorf("inset at 110+: %+v", p)
	}
}

func TestProgress(t *testing.T) {
	st := NewStyles(ANSI)
	for _, c := range []struct {
		frac float64
		want string
	}{{0, "░░░░"}, {1, "████"}, {0.5, "██░░"}, {0.5 + 1.0/32, "██▏░"}, {2, "████"}, {-1, "░░░░"}} {
		if got := stripANSI(st.Progress(c.frac, 4, st.Theme.Accent, "")); got != c.want {
			t.Errorf("Progress(%v) = %q, want %q", c.frac, got, c.want)
		}
	}
	if st.Progress(0.3, 0, "1", "") != "" {
		t.Error("zero width")
	}
}

func TestSpinnerTicksOnlyWhileSpinning(t *testing.T) {
	sp := NewSpinner(true)
	sp.Tick = instant
	if sp.Ensure(false) != nil {
		t.Error("ticked with nothing spinning")
	}
	cmd := sp.Ensure(true)
	if cmd == nil || sp.Ensure(true) != nil {
		t.Fatal("one tick at a time")
	}
	first := sp.View()
	ok, next := sp.Update(cmd(), true)
	if !ok || next == nil || sp.View() == first {
		t.Error("a frame on, and re-armed")
	}
	if _, stop := sp.Update(next(), false); stop != nil || sp.Running() {
		t.Error("stops when nothing spins")
	}
	if ok, _ := sp.Update(NotesWakeMsg{}, true); ok {
		t.Error("claimed another message")
	}
	if NewSpinner(false).View() != NerdSpin[0] || sp.Frames[0] != "|" {
		t.Error("frame sets")
	}
}

func TestHeaderDegrades(t *testing.T) {
	st := NewStyles(ANSI)
	segs := []Segment{
		{Text: "✗ write failed", Keep: true},
		{Text: "Core 0.9.2"},
		{Text: "12.3 GiB free"},
		{Text: "Brandon's iPod"},
	}
	full, short := " ◆ core  Library", " ◆ core"
	for w := 1; w <= 120; w++ {
		h := Header(st, full, short, segs, w)
		if Width(h) > w {
			t.Fatalf("w=%d: %q", w, h)
		}
		if w >= 16 && !strings.Contains(h, "✗ write failed") {
			t.Errorf("w=%d: health dropped: %q", w, h)
		}
		if w < 16 && !strings.HasSuffix("✗ write failed ", h) {
			t.Errorf("w=%d: health's end must stay: %q", w, h)
		}
	}
	if h := Header(st, full, short, segs, 120); !strings.Contains(h, "Library") || !strings.Contains(h, "Brandon's iPod") {
		t.Errorf("wide: %q", h)
	}
	if h := Header(st, full, short, segs, 50); !strings.Contains(h, "Core 0.9.2") || strings.Contains(h, "Brandon's iPod") {
		t.Errorf("the first extra is the last to go: %q", h)
	}
}

func TestTabs(t *testing.T) {
	st := NewStyles(ANSI)
	names := []string{"Library", "Fix", "Summary"}
	for w := 0; w <= 60; w++ {
		if got := Tabs(st, names, 1, w); Width(got) > w {
			t.Errorf("w=%d: %q", w, got)
		}
	}
	if got := Tabs(st, names, 1, 60); !strings.Contains(got, "2 Fix") {
		t.Errorf("numbered: %q", got)
	}
	if got := Tabs(st, names, 1, 26); strings.Contains(got, "2 Fix") || !strings.Contains(got, "Fix") {
		t.Errorf("unnumbered: %q", got)
	}
}
