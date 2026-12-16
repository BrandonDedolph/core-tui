package ui

import (
	"fmt"
	"sort"
	"time"

	tea "github.com/charmbracelet/bubbletea"
)

// NoteKind says how long a note stays and how loudly it speaks.
//
//	NoteBusy   something is under way (a sync, a flash); stays until it
//	           finishes or fails, and shows its age after 5 s
//	NoteOK     a result; gone after 5 s
//	NoteInfo   a heads-up; gone after 10 s
//	NoteWarn   worth reading; stays 20 s
//	NoteErr    went wrong; stays 60 s or until esc, so it isn't missed
//	NoteAlert  needs you (a write was interrupted); stays until dealt with
type NoteKind int

// The kinds, in no particular order: Top ranks them.
const (
	NoteBusy NoteKind = iota
	NoteOK
	NoteInfo
	NoteWarn
	NoteErr
	NoteAlert
)

// TTL is how long a note of each kind lives; 0 means until replaced or
// dismissed.
var TTL = map[NoteKind]time.Duration{
	NoteBusy: 0, NoteOK: 5 * time.Second, NoteInfo: 10 * time.Second,
	NoteWarn: 20 * time.Second, NoteErr: 60 * time.Second, NoteAlert: 0,
}

// Note is one message on the note line.
type Note struct {
	Key   string // what it is about: a later note with the same key replaces it in place
	Kind  NoteKind
	Text  string    // already Clean
	At    time.Time // when this state began (kept across identical re-posts, so age is honest)
	Until time.Time // zero: until replaced or dismissed
}

// MaxNotes bounds the list. A job that posts a note per album must not
// grow it without end.
const MaxNotes = 8

// recent is how long a result outranks a busy note: what you just did is
// answered even while something long keeps running.
const recent = 5 * time.Second

// NotesWakeMsg is Notes' own timer firing: a note may have expired, or a
// busy note's age may need redrawing.
type NotesWakeMsg struct{ at time.Time }

// Notes is the note service every screen posts to — the line above the
// keys. Keyed, so "◌ copying 3 of 40" becomes "✓ synced 40 albums" in the
// same place; kinded, so each state lasts as long as it deserves.
type Notes struct {
	Now  func() time.Time // injectable for tests
	Tick Ticker
	list []Note
	wake time.Time // when the pending NotesWakeMsg is due; zero if none
}

// NewNotes returns an empty service on the given clock (nil: time.Now).
func NewNotes(now func() time.Time) *Notes {
	if now == nil {
		now = time.Now
	}
	return &Notes{Now: now, Tick: tea.Tick}
}

// Set posts or replaces the note under key. Text is cleaned here, so a
// backend error carrying a hostile file name can be passed straight in.
func (n *Notes) Set(key string, kind NoteKind, text string) {
	now := n.Now()
	x := Note{Key: key, Kind: kind, Text: Clean(text, 300), At: now}
	if ttl := TTL[kind]; ttl > 0 {
		x.Until = now.Add(ttl)
	}
	for i := range n.list {
		if n.list[i].Key == key {
			if n.list[i].Kind == kind && n.list[i].Text == x.Text {
				x.At = n.list[i].At // the same state again: keep its age
			}
			n.list[i] = x
			return
		}
	}
	n.list = append(n.list, x)
	for len(n.list) > MaxNotes { // drop the oldest that would go anyway; sticky ones last
		drop := 0
		for i, y := range n.list {
			if !y.Until.IsZero() {
				drop = i
				break
			}
		}
		n.list = append(n.list[:drop], n.list[drop+1:]...)
	}
}

// Clear removes the note under key, if any.
func (n *Notes) Clear(key string) {
	for i := range n.list {
		if n.list[i].Key == key {
			n.list = append(n.list[:i], n.list[i+1:]...)
			return
		}
	}
}

// Dismiss is esc on a main screen: it drops what has been read (results,
// warnings, errors, alerts) and keeps what is still under way. It reports
// whether anything went, so esc can fall through to its next meaning when
// there was nothing to dismiss.
func (n *Notes) Dismiss() bool {
	kept := n.list[:0]
	for _, x := range n.list {
		if x.Kind == NoteBusy {
			kept = append(kept, x)
		}
	}
	gone := len(kept) != len(n.list)
	n.list = kept
	return gone
}

// Expire drops notes whose time is up.
func (n *Notes) Expire() {
	now := n.Now()
	kept := n.list[:0]
	for _, x := range n.list {
		if x.Until.IsZero() || now.Before(x.Until) {
			kept = append(kept, x)
		}
	}
	n.list = kept
}

// Len is how many notes are live.
func (n *Notes) Len() int { return len(n.list) }

// Busy reports whether anything is under way.
func (n *Notes) Busy() bool {
	for _, x := range n.list {
		if x.Kind == NoteBusy {
			return true
		}
	}
	return false
}

// Top orders the notes by what needs you first: alerts, then errors, then
// a result from the last few seconds, then what is under way, then
// warnings, then older results; newest first within a rank.
func (n *Notes) Top() []Note {
	now := n.Now()
	rank := func(x Note) int {
		switch x.Kind {
		case NoteAlert:
			return 0
		case NoteErr:
			return 1
		case NoteOK, NoteInfo:
			if now.Sub(x.At) < recent {
				return 2
			}
			return 5
		case NoteBusy:
			return 3
		}
		return 4
	}
	ns := append([]Note(nil), n.list...)
	sort.SliceStable(ns, func(i, j int) bool {
		if rank(ns[i]) != rank(ns[j]) {
			return rank(ns[i]) < rank(ns[j])
		}
		return ns[i].At.After(ns[j].At)
	})
	return ns
}

// Render draws one note as symbol plus words, never colour alone. escHint
// adds "· esc" to errors and alerts where esc would dismiss them.
func (n *Notes) Render(st *Styles, x Note, escHint bool) string {
	switch x.Kind {
	case NoteBusy:
		s := "◌ " + x.Text
		if d := n.Now().Sub(x.At); d >= 5*time.Second {
			s += " · " + HumanDur(d)
		}
		return st.Warn.Render(s)
	case NoteOK:
		return st.OK.Render("✓ " + x.Text)
	case NoteInfo:
		return st.Dim.Render("· " + x.Text)
	case NoteWarn:
		return st.Warn.Render("! " + x.Text)
	}
	s := st.Bad.Render("✗ " + x.Text)
	if escHint {
		s += st.Dim.Render(" · esc")
	}
	return s
}

// Line is the bar's note line: the most important note, "(+N more)" for
// the rest, cut to w with the count kept whole.
func (n *Notes) Line(st *Styles, w int, escHint bool) string {
	ns := n.Top()
	if len(ns) == 0 || w <= 0 {
		return ""
	}
	more := ""
	if len(ns) > 1 {
		more = st.Dim.Render(fmt.Sprintf("  (+%d more)", len(ns)-1))
	}
	if Width(more) > w/2 {
		more = ""
	}
	return Truncate(n.Render(st, ns[0], escHint), w-Width(more)) + more
}

// Lines gives up to limit notes, one per line, the last carrying the
// count of any left over — for a screen with room to show more than one.
func (n *Notes) Lines(st *Styles, w, limit int, escHint bool) []string {
	ns := n.Top()
	var out []string
	for i, x := range ns {
		if i >= limit {
			break
		}
		l := n.Render(st, x, escHint)
		if i == limit-1 && len(ns) > limit {
			more := st.Dim.Render(fmt.Sprintf("  (+%d more)", len(ns)-limit))
			out = append(out, Truncate(l, w-Width(more))+more)
			break
		}
		out = append(out, Truncate(l, w))
	}
	return out
}

// next is when the note line will next look different on its own: a note
// expiring, or a busy note's age ticking over (each second, once it shows).
func (n *Notes) next() time.Time {
	now := n.Now()
	var t time.Time
	earlier := func(c time.Time) {
		if t.IsZero() || c.Before(t) {
			t = c
		}
	}
	for _, x := range n.list {
		if !x.Until.IsZero() {
			earlier(x.Until)
		}
		if x.Kind == NoteBusy {
			age := now.Sub(x.At)
			if age < 5*time.Second {
				earlier(x.At.Add(5 * time.Second))
			} else {
				earlier(now.Add(time.Second - age%time.Second))
			}
		}
	}
	return t
}

// Wake arms one timer for the next time the note line changes by itself,
// and nothing when no note will. Call it after every Update; it never
// stacks timers, only brings one forward.
func (n *Notes) Wake() tea.Cmd {
	t := n.next()
	if t.IsZero() || (!n.wake.IsZero() && !t.Before(n.wake)) {
		return nil
	}
	n.wake = t
	return n.Tick(max(t.Sub(n.Now()), time.Millisecond), func(time.Time) tea.Msg { return NotesWakeMsg{at: t} })
}

// Update handles NotesWakeMsg: expire, then arm the next wake. ok is false
// for any other message.
func (n *Notes) Update(msg tea.Msg) (ok bool, cmd tea.Cmd) {
	w, is := msg.(NotesWakeMsg)
	if !is {
		return false, nil
	}
	if w.at.Equal(n.wake) {
		n.wake = time.Time{}
	}
	n.Expire()
	return true, n.Wake()
}
