// Package tui is core-tui's app shell: the root Bubble Tea model, the
// screen stack, the header, the tab row, the bar, and the popups drawn
// over a dimmed main screen. The workflow layer (what the tabs actually
// do, wired to core-lib/session) plugs in as Screens; nothing here knows
// what an iPod is beyond the placeholder text in tabs.go.
package tui

import (
	tea "github.com/charmbracelet/bubbletea"

	"github.com/BrandonDedolph/core-tui/internal/ui"
)

// Screen is one thing the app can show: a tab, or a popup pushed over it.
//
// View gets its size passed in and must not change the screen — there is
// no "remember the height for later" in View. Anything layout-dependent
// that Update needs (a list's page size) arrives as a tea.WindowSizeMsg or
// a SizeMsg in Update. That is the rule torrentkit broke and paid for:
// its View swapped the model's width to render popups and restored it in a
// defer.
//
// Update returns the screen to keep, so a screen may be a value type; the
// root replaces its stack entry with whatever comes back.
type Screen interface {
	Update(msg tea.Msg) (Screen, tea.Cmd)
	View(w, h int) string
	Keys() ui.Keymap // what works right now; drives the handler, the bar and help
	Title() string   // the popup's border title; the header's subtitle for a tab
}

// Frame says how a pushed screen is drawn over the main screen.
type Frame int

const (
	// FrameFull is the default: a large accent box with its own note
	// line and key bar at its foot.
	FrameFull Frame = iota
	// FrameCompact is sized to its content and centred (help).
	FrameCompact
	// FrameDialog is a screen that draws its own box (a confirm). It is
	// modal: only its own keys and ctrl+c work while it is up.
	FrameDialog
)

// Framed is implemented by screens that aren't FrameFull.
type Framed interface{ Frame() Frame }

// Spinning is implemented by screens that show a spinner. The root's
// spinner ticks only while the screen on top (or the tab under a popup)
// says so; otherwise nothing redraws on its own.
type Spinning interface{ Spinning() bool }

// Messages a screen sends the root. Screens never hold the root: they ask
// it for things with these, as tea.Cmds, so the stack is changed in
// exactly one place.
type (
	// PushMsg puts a screen on top of the stack.
	PushMsg struct{ Screen Screen }
	// PopMsg removes Screen from the stack, wherever it is — or the top
	// screen when Screen is nil (back). A box that closes itself names
	// itself: by the time its Pop arrives, a job may already have pushed
	// the next question over it, and a bare Pop would close that.
	PopMsg struct{ Screen Screen }
	// NoteMsg posts a note to the bar (see ui.Notes.Set).
	NoteMsg struct {
		Key  string
		Kind ui.NoteKind
		Text string
	}
	// ClearNoteMsg removes a note.
	ClearNoteMsg struct{ Key string }
	// SizeMsg is the size a screen will be drawn at: the body under the
	// tab row for a tab, the inside of the frame for a popup. Sent on every
	// resize and when a screen is pushed, so Update can size lists and
	// pages before View is ever called.
	SizeMsg struct{ W, H int }
	// SpinFrameMsg is the spinner's next frame, sent to the screens that
	// said they were Spinning, so they draw it without reaching into the
	// root from View.
	SpinFrameMsg struct{ Frame string }
	// StatusMsg replaces the header's right-hand segments. The workflow
	// layer sends one whenever session.State changes what they'd say.
	StatusMsg struct{ Segments []ui.Segment }
)

// Push returns a command that pushes s.
func Push(s Screen) tea.Cmd { return func() tea.Msg { return PushMsg{s} } }

// Pop returns a command that pops the top screen.
func Pop() tea.Cmd { return func() tea.Msg { return PopMsg{} } }

// PopScreen returns a command that removes s, wherever it is on the stack.
func PopScreen(s Screen) tea.Cmd { return func() tea.Msg { return PopMsg{s} } }

// Notify returns a command that posts a note.
func Notify(key string, kind ui.NoteKind, text string) tea.Cmd {
	return func() tea.Msg { return NoteMsg{key, kind, text} }
}

func frameOf(s Screen) Frame {
	if f, ok := s.(Framed); ok {
		return f.Frame()
	}
	return FrameFull
}
