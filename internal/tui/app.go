package tui

import (
	"time"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/BrandonDedolph/core-tui/internal/ui"
)

// Options configure the shell. The zero value is a working app: the
// terminal's ANSI colours, the Nerd Font spinner, the real clock and the
// placeholder tabs.
type Options struct {
	Theme      ui.Theme
	ASCII      bool             // plain-ASCII spinner, for terminals without a Nerd Font
	Now        func() time.Time // the notes' clock; nil is time.Now
	Tick       ui.Ticker        // nil is tea.Tick; tests pass one that doesn't sleep
	JobRunning func() bool      // q and ctrl+c ask first while this says true
	// Tabs replaces the placeholder Library, Fix and Summary screens. The
	// workflow layer passes its own here; it must give exactly three, in
	// that order, since the tab row and the 1/2/3 keys name them.
	Tabs func(st *ui.Styles) [3]Screen
	// Hook sees every message before the shell routes it; ok true means
	// it was the hook's own (a job's event, a question) and is done with.
	// This is how the workflow layer talks to session without the shell
	// knowing session exists.
	Hook func(msg tea.Msg, st *ui.Styles) (cmd tea.Cmd, ok bool)
	// Init is run once at start, beside the shell's own.
	Init tea.Cmd
}

// TabNames are the three tabs, in order. They match core-app's window so a
// user moving between the two finds the same things in the same places.
var TabNames = [3]string{"Library", "Fix", "Summary"}

// Model is the root Bubble Tea model. It owns the things every screen
// shares — styles, notes, the spinner, the header — and a stack of
// screens: the current tab at the bottom, popups above it. It holds no
// workflow state of its own; that lives in the screens (and, once wired,
// in session.State).
type Model struct {
	st         *ui.Styles
	notes      *ui.Notes
	spin       *ui.Spinner
	tabs       [3]Screen
	tab        int
	stack      []Screen // popups, bottom first; the tab is under stack[0]
	w, h       int
	status     []ui.Segment
	jobRunning func() bool
	hook       func(tea.Msg, *ui.Styles) (tea.Cmd, bool)
	init       tea.Cmd
}

// New builds the shell.
func New(o Options) *Model {
	if o.Theme == (ui.Theme{}) {
		o.Theme = ui.ANSI
	}
	st := ui.NewStyles(o.Theme)
	m := &Model{
		st:         st,
		notes:      ui.NewNotes(o.Now),
		spin:       ui.NewSpinner(o.ASCII),
		jobRunning: o.JobRunning,
		hook:       o.Hook,
		init:       o.Init,
	}
	if o.Tick != nil {
		m.notes.Tick, m.spin.Tick = o.Tick, o.Tick
	}
	if m.jobRunning == nil {
		m.jobRunning = func() bool { return false }
	}
	if o.Tabs != nil {
		m.tabs = o.Tabs(st)
	} else {
		m.tabs = placeholderTabs(st)
	}
	// the first frame, so a spinner shows before its first tick
	m.each(func(s Screen) bool { _, ok := s.(Spinning); return ok }, SpinFrameMsg{m.spin.View()})
	// Until the workflow layer says otherwise, the app is looking for an
	// iPod. A Keep segment: it is health, and the header never drops it.
	m.status = []ui.Segment{{Text: st.Warn.Render("◌ looking for iPod"), Keep: true}}
	return m
}

// Styles are the shell's styles, for screens built outside it.
func (m *Model) Styles() *ui.Styles { return m.st }

// Init starts whatever ticks the first screen needs (the Library tab's
// spinner, while it looks for an iPod).
func (m *Model) Init() tea.Cmd { return tea.Batch(m.init, m.after()) }

// Update routes one message. Everything that changes the stack, the tab
// or the notes happens here — never in View.
func (m *Model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	cmd := m.update(msg)
	return m, tea.Batch(cmd, m.after())
}

// after re-arms the only two timers the shell has, and only if they have
// something to do: the spinner while a visible screen spins, the notes'
// wake while a note will expire or age.
func (m *Model) after() tea.Cmd {
	return tea.Batch(m.spin.Ensure(m.spinning()), m.notes.Wake())
}

func (m *Model) update(msg tea.Msg) tea.Cmd {
	if m.hook != nil {
		if cmd, ok := m.hook(msg, m.st); ok {
			return cmd
		}
	}
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.w, m.h = msg.Width, msg.Height
		return m.resize()
	case ui.SpinMsg:
		_, cmd := m.spin.Update(msg, m.spinning())
		if !m.spin.Running() {
			return cmd
		}
		frame := SpinFrameMsg{m.spin.View()}
		return tea.Batch(cmd, m.each(func(s Screen) bool {
			sp, ok := s.(Spinning)
			return ok && sp.Spinning()
		}, frame))
	case ui.NotesWakeMsg:
		_, cmd := m.notes.Update(msg)
		return cmd
	case PushMsg:
		return m.push(msg.Screen)
	case PopMsg:
		if msg.Screen != nil {
			m.remove(msg.Screen)
			return nil
		}
		m.pop()
		return nil
	case NoteMsg:
		m.notes.Set(msg.Key, msg.Kind, msg.Text)
		return nil
	case ClearNoteMsg:
		m.notes.Clear(msg.Key)
		return nil
	case StatusMsg:
		m.status = msg.Segments
		return nil
	case tea.KeyMsg:
		return m.key(msg)
	}
	// Anything else (a job's event, a fetch's result) goes to every
	// screen: a tab behind a popup must keep its state current too.
	return m.each(func(Screen) bool { return true }, msg)
}

// each sends msg to every screen that want says yes to, tabs first.
func (m *Model) each(want func(Screen) bool, msg tea.Msg) tea.Cmd {
	var cmds []tea.Cmd
	for i, s := range m.tabs {
		if s != nil && want(s) {
			var c tea.Cmd
			m.tabs[i], c = s.Update(msg)
			cmds = append(cmds, c)
		}
	}
	for i, s := range m.stack {
		if want(s) {
			var c tea.Cmd
			m.stack[i], c = s.Update(msg)
			cmds = append(cmds, c)
		}
	}
	return tea.Batch(cmds...)
}

// top is the screen keys go to: the top popup, else the current tab.
func (m *Model) top() Screen {
	if n := len(m.stack); n > 0 {
		return m.stack[n-1]
	}
	return m.tabs[m.tab]
}

// updateTop sends msg to the top screen alone.
func (m *Model) updateTop(msg tea.Msg) tea.Cmd {
	var cmd tea.Cmd
	if n := len(m.stack); n > 0 {
		m.stack[n-1], cmd = m.stack[n-1].Update(msg)
	} else {
		m.tabs[m.tab], cmd = m.tabs[m.tab].Update(msg)
	}
	return cmd
}

func (m *Model) push(s Screen) tea.Cmd {
	if s == nil {
		return nil
	}
	m.stack = append(m.stack, s)
	if m.w == 0 {
		return nil // sized on the first WindowSizeMsg
	}
	w, h := m.popupContent(m.w, m.h, frameOf(s))
	return m.updateTop(SizeMsg{w, h})
}

// remove takes s off the stack, if it is still there.
func (m *Model) remove(s Screen) {
	for i := len(m.stack) - 1; i >= 0; i-- {
		if m.stack[i] == s {
			m.stack = append(m.stack[:i], m.stack[i+1:]...)
			return
		}
	}
}

func (m *Model) pop() {
	if n := len(m.stack); n > 0 {
		m.stack = m.stack[:n-1]
	}
}

// resize tells every screen the size it will be drawn at.
func (m *Model) resize() tea.Cmd {
	l := layoutFor(m.h)
	var cmds []tea.Cmd
	for i, s := range m.tabs {
		var c tea.Cmd
		m.tabs[i], c = s.Update(SizeMsg{m.w, l.body})
		cmds = append(cmds, c)
	}
	for i, s := range m.stack {
		w, h := m.popupContent(m.w, m.h, frameOf(s))
		var c tea.Cmd
		m.stack[i], c = s.Update(SizeMsg{w, h})
		cmds = append(cmds, c)
	}
	return tea.Batch(cmds...)
}

// spinning: does the screen in front spin? Under a popup the tab is
// dimmed and its spinner would only redraw a grey line, so only the top
// screen counts.
func (m *Model) spinning() bool {
	s, ok := m.top().(Spinning)
	return ok && s.Spinning()
}

func (m *Model) setTab(i int) {
	m.tab = (i + len(m.tabs)) % len(m.tabs)
}
