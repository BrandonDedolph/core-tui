package ui

import (
	"strings"
	"testing"
	"time"

	tea "github.com/charmbracelet/bubbletea"
)

// clock is a test clock that moves only when told.
type clock struct{ t time.Time }

func (c *clock) now() time.Time      { return c.t }
func (c *clock) add(d time.Duration) { c.t = c.t.Add(d) }
func newClock() *clock               { return &clock{time.Date(2026, 12, 1, 12, 0, 0, 0, time.UTC)} }
func instant(_ time.Duration, fn func(time.Time) tea.Msg) tea.Cmd {
	return func() tea.Msg { return fn(time.Time{}) }
}

func TestNotesReplaceAndExpire(t *testing.T) {
	c := newClock()
	n := NewNotes(c.now)
	st := NewStyles(ANSI)
	n.Set("sync", NoteBusy, "copying 1 of 40")
	c.add(3 * time.Second)
	n.Set("sync", NoteBusy, "copying 1 of 40") // the same state: keeps its age
	c.add(3 * time.Second)
	if l := n.Line(st, 80, false); !strings.Contains(l, "copying 1 of 40 · 6s") {
		t.Errorf("busy age: %q", l)
	}
	n.Set("sync", NoteOK, "synced 40 albums")
	if n.Len() != 1 || !strings.Contains(n.Line(st, 80, false), "✓ synced 40 albums") {
		t.Errorf("replaced in place: %q", n.Line(st, 80, false))
	}
	c.add(6 * time.Second)
	n.Expire()
	if n.Len() != 0 {
		t.Errorf("ok note outlived its TTL")
	}
	n.Set("a", NoteAlert, "write interrupted")
	c.add(24 * time.Hour)
	n.Expire()
	if n.Len() != 1 {
		t.Errorf("an alert has no TTL")
	}
}

func TestNotesPriority(t *testing.T) {
	c := newClock()
	n := NewNotes(c.now)
	st := NewStyles(ANSI)
	n.Set("sync", NoteBusy, "syncing")
	n.Set("w", NoteWarn, "low space")
	c.add(time.Second)
	n.Set("art", NoteOK, "art fetched")
	if top := n.Top(); top[0].Key != "art" {
		t.Errorf("a fresh result first: %v", top[0].Key)
	}
	c.add(6 * time.Second) // the result is old now (and expired, but not yet swept)
	if top := n.Top(); top[0].Key != "sync" {
		t.Errorf("then what is under way: %v", top[0].Key)
	}
	n.Set("e", NoteErr, "can't read Album\x1b[2J")
	l := n.Line(st, 80, true)
	if !strings.Contains(l, "✗ can't read Album") || !strings.Contains(l, "(+3 more)") || !strings.Contains(l, "· esc") {
		t.Errorf("error first, with count and esc hint: %q", l)
	}
	if strings.Contains(l, "\x1b[2J") {
		t.Errorf("a hostile name reached the note line: %q", l)
	}
	if Width(n.Line(st, 20, true)) > 20 {
		t.Errorf("note line too wide: %q", n.Line(st, 20, true))
	}
	if got := n.Lines(st, 80, 2, false); len(got) != 2 || !strings.Contains(got[1], "(+2 more)") {
		t.Errorf("Lines: %q", got)
	}
	if !n.Dismiss() || n.Len() != 1 || !n.Busy() {
		t.Errorf("dismiss keeps only busy notes: %d", n.Len())
	}
	if n.Dismiss() {
		t.Error("nothing left to dismiss")
	}
}

func TestNotesBounded(t *testing.T) {
	n := NewNotes(newClock().now)
	n.Set("busy", NoteBusy, "long job")
	for i := range 20 {
		n.Set(string(rune('a'+i)), NoteOK, "x")
	}
	if n.Len() != MaxNotes || !n.Busy() {
		t.Errorf("%d notes, busy kept %v", n.Len(), n.Busy())
	}
}

func TestNotesWake(t *testing.T) {
	c := newClock()
	n := NewNotes(c.now)
	n.Tick = instant
	if n.Wake() != nil {
		t.Error("no notes, no timer")
	}
	n.Set("x", NoteOK, "done")
	cmd := n.Wake()
	if cmd == nil {
		t.Fatal("a note that expires needs a wake")
	}
	if n.Wake() != nil {
		t.Error("timers must not stack")
	}
	c.add(5 * time.Second)
	ok, next := n.Update(cmd())
	if !ok || n.Len() != 0 || next != nil {
		t.Errorf("wake expired it (%v, %d, %v)", ok, n.Len(), next != nil)
	}
	if ok, _ := n.Update(SpinMsg{}); ok {
		t.Error("Update claimed someone else's message")
	}
}
