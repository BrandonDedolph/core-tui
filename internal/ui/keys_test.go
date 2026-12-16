package ui

import (
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
)

func testKeymap(selected *bool) Keymap {
	return NewKeymap(
		Binding{Keys: []string{"enter"}, Label: "open", Group: "List", Enabled: func() bool { return *selected }},
		Binding{Keys: []string{"a"}, Label: "add music", Group: "List", Run: func() tea.Cmd { return tea.Quit }},
		Binding{Keys: []string{"D"}, Label: "delete", Help: "delete the album's files", Group: "List", Danger: true},
		Binding{Keys: []string{"j", "down"}, Help: "move down", Group: "List"},
		Binding{Keys: []string{"?"}, Label: "help", Group: "App"},
		Binding{Keys: []string{"q"}, Label: "quit", Group: "App"},
	)
}

func TestKeymapLookup(t *testing.T) {
	sel := false
	km := testKeymap(&sel)
	if _, ok := km.Lookup("enter"); ok {
		t.Error("a disabled binding was found")
	}
	sel = true
	if b, ok := km.Lookup("enter"); !ok || b.Label != "open" {
		t.Error("enabled binding not found")
	}
	if b, ok := km.Lookup("a"); !ok || b.Run == nil {
		t.Error("a binding's action")
	} else if _, quit := b.Run()().(tea.QuitMsg); !quit {
		t.Error("ran the wrong action")
	}
	if b, ok := km.Lookup("down"); !ok || b.Help != "move down" {
		t.Error("second key of a binding")
	}
	// a screen's keys shadow the app's
	screen := NewKeymap(Binding{Keys: []string{"q"}, Label: "back"})
	if b, _ := screen.Merge(km).Lookup("q"); b.Label != "back" {
		t.Errorf("shadowing: %q", b.Label)
	}
	if bar := screen.Merge(km).Bar(NewStyles(ANSI), 200); strings.Contains(bar, "quit") {
		t.Errorf("a shadowed binding is on the bar: %q", bar)
	}
	if !IsHeavy("D") || IsHeavy("d") || IsHeavy("enter") {
		t.Error("IsHeavy")
	}
}

func TestKeymapValidate(t *testing.T) {
	sel := true
	if err := testKeymap(&sel).Validate(); err != nil {
		t.Errorf("valid keymap: %v", err)
	}
	bad := NewKeymap(
		Binding{Keys: []string{"d"}, Label: "delete", Danger: true},
		Binding{Keys: []string{"x"}, Label: "one"},
		Binding{Keys: []string{"x"}, Label: "two"},
	)
	err := bad.Validate()
	if err == nil || !strings.Contains(err.Error(), "capital") || !strings.Contains(err.Error(), "twice") {
		t.Errorf("Validate: %v", err)
	}
}

func TestKeymapBar(t *testing.T) {
	st := NewStyles(ANSI)
	sel := true
	km := testKeymap(&sel)
	for w := 1; w <= 120; w++ {
		bar := km.Bar(st, w)
		if Width(bar) > w {
			t.Fatalf("w=%d: bar %d wide: %q", w, Width(bar), bar)
		}
		if w >= 10 && !strings.HasSuffix(strings.TrimRight(bar, " "), "help") {
			t.Errorf("w=%d: help not pinned right: %q", w, bar)
		}
	}
	wide := km.Bar(st, 120)
	if !strings.Contains(wide, "open") || !strings.Contains(wide, "delete") || strings.Contains(wide, "move down") {
		t.Errorf("wide bar: %q", wide)
	}
	if strings.Index(wide, "open") > strings.Index(wide, "add music") {
		t.Error("bar order follows the keymap")
	}
	sel = false
	if strings.Contains(km.Bar(st, 120), "open") {
		t.Error("a disabled key is on the bar")
	}
	if narrow := km.Bar(st, 30); !strings.Contains(narrow, "open") && sel {
		t.Errorf("narrow: %q", narrow)
	}
}

func TestKeymapHelp(t *testing.T) {
	st := NewStyles(ANSI)
	sel := false
	km := testKeymap(&sel)
	lines := km.Help(st, 60, 100)
	all := strings.Join(lines, "\n")
	for _, want := range []string{"List", "App", "delete the album's files", "move down", "j ↓", "open"} {
		if !strings.Contains(all, want) {
			t.Errorf("help lacks %q:\n%s", want, all)
		}
	}
	for _, l := range lines {
		if Width(l) > 60 {
			t.Errorf("help line too wide: %q", l)
		}
	}
	if short := km.Help(st, 60, 4); len(short) != 4 || !strings.Contains(short[3], "more lines") {
		t.Errorf("short help: %q", short)
	}
}
