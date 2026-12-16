package tui

import (
	"strings"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/BrandonDedolph/core-tui/internal/ui"
)

// The three tabs as placeholders: empty states that teach the next key,
// and a few keys that exercise the foundation (a note, a capital-key
// confirm, a typed confirm) so the shell can be driven end to end before
// the workflow layer exists. Each is replaced wholesale via Options.Tabs.

func placeholderTabs(st *ui.Styles) [3]Screen {
	return [3]Screen{&libraryTab{st: st}, &fixTab{st: st}, &summaryTab{st: st}}
}

// emptyState draws a tab's empty state in a focused panel of w×h: one or
// two dim sentences, the key they teach in accent.
func emptyState(st *ui.Styles, title string, w, h int, paras ...string) string {
	inner := max(w-4, 1)
	var lines []string
	for i, p := range paras {
		if i > 0 {
			lines = append(lines, "")
		}
		lines = append(lines, ui.Wrap(p, inner)...)
	}
	if h < 3 || w < 12 { // no room for a frame
		return strings.Join(ui.Pad(ui.Clip(lines, w), h), "\n")
	}
	return strings.Join(st.Panel(title, lines, w, h, true), "\n")
}

// libraryTab: no iPod yet, looking.
type libraryTab struct {
	st   *ui.Styles
	spin string
}

func (t *libraryTab) Update(msg tea.Msg) (Screen, tea.Cmd) {
	if f, ok := msg.(SpinFrameMsg); ok {
		t.spin = f.Frame
	}
	return t, nil
}

func (t *libraryTab) View(w, h int) string {
	return emptyState(t.st, "Library", w, h,
		t.st.Dim.Render("Plug in your iPod in disk mode — hold ")+t.st.Key.Render("Select+Play")+t.st.Dim.Render(" while it restarts."),
		t.st.Warn.Render(t.spin+" Looking…"))
}

// Spinning: the "Looking…" spinner turns while this tab is in front.
func (t *libraryTab) Spinning() bool { return true }

func (t *libraryTab) Keys() ui.Keymap {
	return ui.NewKeymap(ui.Binding{Keys: []string{"r"}, Label: "look again", Help: "look for an iPod now, rather than at the next poll",
		Group: "Library", Run: func() tea.Cmd { return Notify("look", ui.NoteInfo, "Looking for an iPod…") }})
}

func (t *libraryTab) Title() string { return "Library" }

// fixTab: nothing checked yet. F shows a capital-key confirm with a card.
type fixTab struct{ st *ui.Styles }

func (t *fixTab) Update(tea.Msg) (Screen, tea.Cmd) { return t, nil }

func (t *fixTab) View(w, h int) string {
	return emptyState(t.st, "Fix", w, h,
		t.st.Dim.Render("Nothing checked yet. Press ")+t.st.Key.Render("c")+
			t.st.Dim.Render(" to check the music folder for missing art, bad tags and files the iPod can't play."))
}

func (t *fixTab) Keys() ui.Keymap {
	return ui.NewKeymap(
		ui.Binding{Keys: []string{"c"}, Label: "check", Help: "check the music folder", Group: "Fix",
			Run: func() tea.Cmd { return Notify("check", ui.NoteWarn, "Checking isn't wired up yet") }},
		ui.Binding{Keys: []string{"F"}, Label: "fix all", Help: "fix everything the check found (asks first)", Group: "Fix", Danger: true,
			Run: func() tea.Cmd {
				return Push(NewConfirm(t.st, &ui.Confirm{
					Title:   "Fix everything?",
					Body:    []string{"Renames and retags files in your music folder. Every change is logged and can be undone from the Fix tab."},
					Rows:    []ui.Row{{Label: "folder", Value: "~/Music"}, {Label: "changes", Value: "none yet (placeholder)"}},
					Choices: []ui.Choice{{Key: "F", Label: "fix all", Danger: true}, {Key: "esc", Label: "cancel"}},
				}, func(key string) tea.Cmd {
					if key == "F" {
						return Notify("fix", ui.NoteWarn, "Fixing isn't wired up yet")
					}
					return nil
				}))
			}},
	)
}

func (t *fixTab) Title() string { return "Fix" }

// summaryTab: no iPod. W shows the typed confirmation firmware writes use.
type summaryTab struct{ st *ui.Styles }

func (t *summaryTab) Update(tea.Msg) (Screen, tea.Cmd) { return t, nil }

func (t *summaryTab) View(w, h int) string {
	return emptyState(t.st, "Summary", w, h,
		t.st.Dim.Render("No iPod yet. Once one is found, this shows its name, firmware, free space and backups."),
		t.st.Dim.Render("Press ")+t.st.Key.Render("W")+t.st.Dim.Render(" to install Core on it."))
}

func (t *summaryTab) Keys() ui.Keymap {
	return ui.NewKeymap(ui.Binding{Keys: []string{"W"}, Label: "install Core", Help: "write Core's firmware to the iPod (asks you to type \"write\")",
		Group: "Summary", Danger: true, Run: func() tea.Cmd {
			return Push(NewConfirm(t.st, &ui.Confirm{
				Title: "Install Core?",
				Body: []string{"Writes Core's firmware to the iPod's firmware partition. " +
					"Apple's firmware is backed up first; don't unplug the iPod until it says done."},
				Rows:    []ui.Row{{Label: "iPod", Value: "none found (placeholder)"}, {Label: "firmware", Value: "Core (latest)"}},
				Choices: []ui.Choice{{Key: "enter", Label: "write firmware", Danger: true}, {Key: "esc", Label: "cancel"}},
				Word:    "write",
			}, func(key string) tea.Cmd {
				if key == "enter" {
					return Notify("install", ui.NoteWarn, "Installing isn't wired up yet")
				}
				return nil
			}))
		}})
}

func (t *summaryTab) Title() string { return "Summary" }
