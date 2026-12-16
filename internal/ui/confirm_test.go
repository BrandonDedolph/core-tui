package ui

import (
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
)

func runes(s string) tea.KeyMsg { return tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune(s)} }

var (
	enterKey = tea.KeyMsg{Type: tea.KeyEnter}
	escKey   = tea.KeyMsg{Type: tea.KeyEsc}
)

func dropAlbum() *Confirm {
	return &Confirm{
		Title:   "Drop this album?",
		Body:    []string{"It stays in your music folder; only the iPod's copy goes."},
		Rows:    []Row{{"album", Clean("Homogenic\x1b[2J", 0)}, {"tracks", "10"}},
		Choices: []Choice{{Key: "y", Label: "drop"}, {Key: "D", Label: "delete files too", Danger: true}},
	}
}

func TestConfirmChoices(t *testing.T) {
	c := dropAlbum()
	if k, done := c.Update(runes("j")); done || k != "" {
		t.Error("a stray key answered the question")
	}
	if k, done := c.Update(runes("d")); done {
		t.Errorf("lowercase d took the capital-D choice: %q", k)
	}
	if k, done := c.Update(runes("D")); !done || k != "D" {
		t.Errorf("D: %q %v", k, done)
	}
	if k, done := dropAlbum().Update(escKey); !done || k != CancelKey {
		t.Errorf("esc always cancels: %q %v", k, done)
	}
	km := c.Keymap()
	if err := km.Validate(); err != nil {
		t.Error(err)
	}
	if _, ok := km.Lookup("esc"); !ok {
		t.Error("the keymap has no cancel")
	}
	if line := c.Line(NewStyles(ANSI)); !strings.Contains(line, "delete files too") || !strings.Contains(line, "cancel") {
		t.Errorf("Line: %q", line)
	}
}

func TestConfirmTyped(t *testing.T) {
	c := &Confirm{Title: "Install Core?", Word: "write",
		Choices: []Choice{{Key: "enter", Label: "write firmware", Danger: true}, {Key: "esc", Label: "cancel"}}}
	if !c.Keymap().Typing {
		t.Error("a typed confirm takes text")
	}
	if _, done := c.Update(enterKey); done {
		t.Error("enter before typing")
	}
	for _, r := range "wrte" {
		c.Update(runes(string(r)))
	}
	if _, done := c.Update(enterKey); done {
		t.Error("enter with a typo")
	}
	if _, ok := c.Keymap().Lookup("enter"); ok {
		t.Error("enter is enabled before the word is typed")
	}
	c.Update(tea.KeyMsg{Type: tea.KeyBackspace})
	c.Update(tea.KeyMsg{Type: tea.KeyBackspace})
	c.Update(runes("i"))
	c.Update(runes("t"))
	c.Update(runes("e"))
	if c.Typed() != "write" || !c.Ready() {
		t.Fatalf("typed %q", c.Typed())
	}
	if k, done := c.Update(enterKey); !done || k != "enter" {
		t.Errorf("enter after typing: %q %v", k, done)
	}
	c.Update(runes(strings.Repeat("x", 100)))
	if len(c.Typed()) > len("write")+8 {
		t.Errorf("typed field unbounded: %d", len(c.Typed()))
	}
}

// TestConfirmViewKeepsWayOut: whatever the size, the box fits and its
// cancel key is still on screen.
func TestConfirmViewKeepsWayOut(t *testing.T) {
	st := NewStyles(ANSI)
	typed := &Confirm{Title: "Install Core?", Word: "write", Body: []string{strings.Repeat("A long explanation. ", 20)},
		Rows:    []Row{{"iPod", "Brandon's iPod"}, {"firmware", "Core 0.9.2"}},
		Choices: []Choice{{Key: "enter", Label: "write firmware", Danger: true}, {Key: "esc", Label: "cancel"}}}
	for _, c := range []*Confirm{dropAlbum(), typed} {
		for w := 8; w <= 120; w += 7 {
			for h := 3; h <= 30; h += 3 {
				lines := c.View(st, w, h)
				if len(lines) > h {
					t.Errorf("%dx%d: %d lines", w, h, len(lines))
				}
				all := strings.Join(lines, "\n")
				for _, l := range lines {
					if Width(l) > w {
						t.Errorf("%dx%d: wide line %q", w, h, l)
					}
				}
				if w >= 30 && h >= 6 && !strings.Contains(all, "cancel") {
					t.Errorf("%dx%d lost its cancel key:\n%s", w, h, all)
				}
				if w >= 40 && h >= 8 && c.Word != "" && !strings.Contains(all, "type write") {
					t.Errorf("%dx%d lost the typed field:\n%s", w, h, all)
				}
			}
		}
	}
	if all := strings.Join(dropAlbum().View(st, 80, 20), "\n"); !strings.Contains(all, "Homogenic") || strings.Contains(all, "\x1b[2J") {
		t.Errorf("card:\n%s", all)
	}
}
