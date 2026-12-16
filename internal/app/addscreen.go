package app

import (
	"os"
	"path/filepath"
	"strings"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/BrandonDedolph/core-tui/internal/tui"
	"github.com/BrandonDedolph/core-tui/internal/ui"
)

// addScreen is Add to iPod: the folders picked so far, and the keys to pick
// more, drop one, and go. Going runs session's AddToIPod, which previews
// what it found and asks before copying anything.
type addScreen struct {
	c       *Controller
	st      *ui.Styles
	folders []string
	cur     cursor
}

func newAddScreen(c *Controller, st *ui.Styles) *addScreen { return &addScreen{c: c, st: st} }

func (s *addScreen) Title() string { return "Add to iPod" }

func (s *addScreen) Update(msg tea.Msg) (tui.Screen, tea.Cmd) {
	switch msg := msg.(type) {
	case tui.SizeMsg:
		s.cur.page = max(msg.H-6, 1)
		s.cur.clamp(len(s.folders))
	case addFolderMsg:
		if msg.s == s {
			s.add(msg.path)
		}
	case tea.KeyMsg:
		s.cur.move(msg.String(), len(s.folders))
	}
	return s, nil
}

// addFolderMsg carries a path from the path box back to this screen.
type addFolderMsg struct {
	s    *addScreen
	path string
}

func (s *addScreen) add(p string) {
	p = filepath.Clean(p)
	for _, f := range s.folders {
		if f == p {
			return
		}
	}
	s.folders = append(s.folders, p)
	s.cur.sel = len(s.folders) - 1
	s.cur.clamp(len(s.folders))
	s.c.lastAddDir = filepath.Dir(p)
}

func (s *addScreen) pick() tea.Cmd {
	start := s.c.lastAddDir
	if start == "" {
		if home, err := os.UserHomeDir(); err == nil {
			start = home
		}
	}
	if start != "" && !strings.HasSuffix(start, string(filepath.Separator)) {
		start += string(filepath.Separator)
	}
	return tui.Push(newPathScreen(s.st, "Folder to add",
		"An album folder, or a folder of albums. tab completes; you can also drag a folder in.",
		tildeHome(start), func(p string) tea.Cmd {
			st, err := os.Stat(p)
			if err != nil || !st.IsDir() {
				return tui.Notify("add", ui.NoteWarn, "Not a folder: "+ui.Clean(p, 200))
			}
			return func() tea.Msg { return addFolderMsg{s, p} }
		}))
}

func (s *addScreen) Keys() ui.Keymap {
	c := s.c
	return ui.NewKeymap(
		ui.Binding{Keys: []string{"j", "down", "k", "up"}, Cap: "j/k", Help: "move", Group: "Add to iPod"},
		ui.Binding{Keys: []string{"a"}, Label: "add folder", Help: "pick another folder", Group: "Add to iPod", Run: s.pick},
		ui.Binding{Keys: []string{"d", "backspace"}, Label: "drop", Help: "take the selected folder off the list", Group: "Add to iPod",
			Enabled: func() bool { return len(s.folders) > 0 }, Run: func() tea.Cmd {
				i := s.cur.sel
				s.folders = append(s.folders[:i], s.folders[i+1:]...)
				s.cur.clamp(len(s.folders))
				return nil
			}},
		ui.Binding{Keys: []string{"enter"}, Label: "preview & add", Help: "see what will be copied, then confirm", Group: "Add to iPod",
			Enabled: func() bool { return len(s.folders) > 0 && c.idle() && c.mounted() }, Run: func() tea.Cmd {
				in := c.St.AddInputFrom(c.Cfg, s.folders)
				return tea.Sequence(tui.PopScreen(s), c.Start(c.W.AddToIPod(in)))
			}},
	)
}

func (s *addScreen) View(w, h int) string {
	st := s.st
	lines := ui.Wrap(st.Dim.Render("New music onto the iPod, beside what is already there. Nothing on the iPod is removed, "+
		"and you don't need a music folder for this."), w)
	lines = append(lines, "")
	if len(s.folders) == 0 {
		lines = append(lines, st.Dim.Render("No folders yet. Press ")+st.Key.Render("a")+st.Dim.Render(" to pick one."))
		return strings.Join(ui.Clip(lines, w), "\n")
	}
	rows := max(h-len(lines)-1, 1)
	from, to := s.cur.window(len(s.folders), rows)
	for i := from; i < to; i++ {
		line := "  " + ui.Truncate(ui.Clean(tildeHome(s.folders[i]), 0), max(w-2, 1))
		if i == s.cur.sel {
			line = selRow(st, line, w)
		}
		lines = append(lines, line)
	}
	if !s.c.mounted() {
		lines = append(lines, "", st.Warn.Render("Plug the iPod in to add these."))
	}
	return strings.Join(ui.Clip(lines, w), "\n")
}

// tildeHome shows a path under the home folder as ~/…
func tildeHome(p string) string {
	home, err := os.UserHomeDir()
	if err != nil || home == "" {
		return p
	}
	if p == home {
		return "~"
	}
	if strings.HasPrefix(p, home+string(filepath.Separator)) {
		return "~" + p[len(home):]
	}
	return p
}
