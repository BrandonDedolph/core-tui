package tui

import (
	tea "github.com/charmbracelet/bubbletea"

	"github.com/BrandonDedolph/core-tui/internal/ui"
)

// key routes a key press. The keymap is the router: the top screen's
// keys first, then the app's (so a screen can shadow an app key), and a
// binding with a Run does its thing. A key no binding runs goes to the
// top screen's own Update — that is how lists move their cursor and how
// a screen handles keys whose binding has no Run.
//
// A screen that is taking text (Keymap.Typing) gets every key but ctrl+c
// first, so typing "quit" into a box types it.
func (m *Model) key(k tea.KeyMsg) tea.Cmd {
	s := k.String()
	km := m.top().Keys()
	if km.Typing && s != "ctrl+c" {
		return m.updateTop(k)
	}
	if b, ok := km.Merge(m.appKeys()).Lookup(s); ok && b.Run != nil {
		return b.Run()
	}
	return m.updateTop(k)
}

// Keys is what works right now — the top screen's keys, then the app's —
// as the bar and help show them.
func (m *Model) Keys() ui.Keymap { return m.top().Keys().Merge(m.appKeys()) }

// appKeys are the shell's own keys for what is on top now.
func (m *Model) appKeys() ui.Keymap {
	if n := len(m.stack); n > 0 {
		return m.keysFor(m.stack[n-1])
	}
	return m.keysFor(nil)
}

// keysFor is the shell's own keys with popup on top (nil: none): tabs and
// quit on a main screen, back in a popup, nothing but ctrl+c in a dialog
// (a question must be answered or cancelled, not walked away from with a
// tab key).
func (m *Model) keysFor(popup Screen) ui.Keymap {
	ctrlC := ui.Binding{Keys: []string{"ctrl+c"}, Help: "quit from anywhere (asks first while a job runs; twice quits)", Group: "App", Run: m.quit}
	if popup != nil {
		if frameOf(popup) == FrameDialog {
			return ui.NewKeymap(ctrlC)
		}
		return ui.NewKeymap(
			ui.Binding{Keys: []string{"esc", "q"}, Label: "back", Help: "close this and go back", Group: "App",
				Run: func() tea.Cmd { m.pop(); return nil }},
			ui.Binding{Keys: []string{"?"}, Label: "help", Help: "the keys for this screen", Group: "App", Run: m.help},
			ctrlC,
		)
	}
	tab := func(i int) func() tea.Cmd { return func() tea.Cmd { m.setTab(i); return nil } }
	return ui.NewKeymap(
		ui.Binding{Keys: []string{"1"}, Help: TabNames[0] + ": your music folder", Group: "Tabs", Run: tab(0)},
		ui.Binding{Keys: []string{"2"}, Help: TabNames[1] + ": what is wrong with the music, and fixing it", Group: "Tabs", Run: tab(1)},
		ui.Binding{Keys: []string{"3"}, Help: TabNames[2] + ": the iPod, its firmware and backups", Group: "Tabs", Run: tab(2)},
		ui.Binding{Keys: []string{"tab"}, Help: "next tab", Group: "Tabs", Run: func() tea.Cmd { m.setTab(m.tab + 1); return nil }},
		ui.Binding{Keys: []string{"shift+tab"}, Help: "previous tab", Group: "Tabs", Run: func() tea.Cmd { m.setTab(m.tab - 1); return nil }},
		ui.Binding{Keys: []string{"l"}, Label: "log", Help: "what core-tui has done, as it happens", Group: "App",
			Run: func() tea.Cmd { return m.push(newLogScreen(m.st)) }},
		ui.Binding{Keys: []string{"esc"}, Help: "dismiss notes (what is still running stays)", Group: "App",
			Enabled: func() bool { return m.notes.Len() > 0 }, Run: func() tea.Cmd { m.notes.Dismiss(); return nil }},
		ui.Binding{Keys: []string{"?"}, Label: "help", Help: "this help", Group: "App", Run: m.help},
		ui.Binding{Keys: []string{"q"}, Label: "quit", Help: "quit (asks first while a job runs)", Group: "App", Run: m.quit},
		ctrlC,
	)
}

// help pushes the help popup for what works right now. It is a snapshot
// of the keymap's bindings, but their Enabled funcs stay live.
func (m *Model) help() tea.Cmd {
	return m.push(newHelpScreen(m.st, m.Keys()))
}

// quitConfirmTitle marks the quit question, so a second ctrl+c can tell
// it is already being asked.
const quitConfirmTitle = "Quit while a job runs?"

// quit quits, unless a job is running: then it asks, since quitting stops
// the job partway, and a firmware write stopped partway is the one thing
// this app can do that needs a restore to undo. ctrl+c while the question
// is up quits anyway — the escape hatch for a hung job.
func (m *Model) quit() tea.Cmd {
	if !m.jobRunning() {
		return tea.Quit
	}
	if c, ok := m.top().(*ConfirmScreen); ok && c.Confirm.Title == quitConfirmTitle {
		return tea.Quit
	}
	return m.push(NewConfirm(m.st, &ui.Confirm{
		Title: quitConfirmTitle,
		Body: []string{"Core is still working on your iPod. Quitting stops it partway; " +
			"a firmware write stopped partway can leave the iPod needing a restore."},
		Choices: []ui.Choice{{Key: "Q", Label: "quit anyway", Danger: true}, {Key: "esc", Label: "keep it running"}},
	}, func(key string) tea.Cmd {
		if key == "Q" {
			return tea.Quit
		}
		return nil
	}))
}
