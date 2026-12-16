package tui

import (
	"strings"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/BrandonDedolph/core-tui/internal/ui"
)

// ConfirmScreen is a ui.Confirm as a dialog on the stack. When it is
// answered it pops itself, then runs on with the chosen key (ui.CancelKey
// for cancel), so the screen that asked decides what the answer means.
type ConfirmScreen struct {
	Confirm *ui.Confirm
	st      *ui.Styles
	on      func(key string) tea.Cmd
}

// NewConfirm wraps c for pushing. on may be nil (a notice with only "ok").
func NewConfirm(st *ui.Styles, c *ui.Confirm, on func(key string) tea.Cmd) *ConfirmScreen {
	return &ConfirmScreen{Confirm: c, st: st, on: on}
}

// Update feeds keys to the box.
func (s *ConfirmScreen) Update(msg tea.Msg) (Screen, tea.Cmd) {
	k, ok := msg.(tea.KeyMsg)
	if !ok {
		return s, nil
	}
	key, done := s.Confirm.Update(k)
	if !done {
		return s, nil
	}
	var then tea.Cmd
	if s.on != nil {
		then = s.on(key)
	}
	if key == ui.CancelKey && then == nil {
		then = Notify("confirm", ui.NoteInfo, "Cancelled")
	}
	return s, tea.Sequence(PopScreen(s), then)
}

// View draws the box; the root centres it.
func (s *ConfirmScreen) View(w, h int) string {
	return strings.Join(s.Confirm.View(s.st, w, h), "\n")
}

// Keys are the box's choices.
func (s *ConfirmScreen) Keys() ui.Keymap { return s.Confirm.Keymap() }

// Title is the question.
func (s *ConfirmScreen) Title() string { return s.Confirm.Title }

// Frame: it draws its own box, and is modal.
func (s *ConfirmScreen) Frame() Frame { return FrameDialog }

// helpScreen is the ? popup: the keymap's Help table, sized to fit. Any
// key closes it, as in torrentkit — help is read, then dismissed, and
// hunting for the one key that closes it is a bad first lesson.
type helpScreen struct {
	st *ui.Styles
	km ui.Keymap
}

func newHelpScreen(st *ui.Styles, km ui.Keymap) *helpScreen { return &helpScreen{st, km} }

func (s *helpScreen) Update(msg tea.Msg) (Screen, tea.Cmd) {
	if _, ok := msg.(tea.KeyMsg); ok {
		return s, Pop()
	}
	return s, nil
}

func (s *helpScreen) View(w, h int) string { return strings.Join(s.km.Help(s.st, w, h), "\n") }

// Keys: ? and esc close it (shadowing the app's ?, which would open
// another); the bar says "any key".
func (s *helpScreen) Keys() ui.Keymap {
	return ui.NewKeymap(ui.Binding{Keys: []string{"esc", "?", "q"}, Cap: "any key", Label: "back", Group: "Help"})
}

func (s *helpScreen) Title() string { return "Keys" }
func (s *helpScreen) Frame() Frame  { return FrameCompact }

// logScreen is a placeholder for the log popup: core-app's log drawer,
// as a popup. The workflow layer replaces it with one fed by
// session.State.Log.
type logScreen struct{ st *ui.Styles }

func newLogScreen(st *ui.Styles) *logScreen { return &logScreen{st} }

func (s *logScreen) Update(tea.Msg) (Screen, tea.Cmd) { return s, nil }

func (s *logScreen) View(w, h int) string {
	return strings.Join(ui.Wrap(s.st.Dim.Render("Nothing has run yet. A sync, a check or a firmware write logs here as it happens."), w), "\n")
}

func (s *logScreen) Keys() ui.Keymap { return ui.Keymap{} }
func (s *logScreen) Title() string   { return "Log" }
