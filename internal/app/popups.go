package app

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/BrandonDedolph/core-lib/session"
	"github.com/BrandonDedolph/core-tui/internal/tui"
	"github.com/BrandonDedolph/core-tui/internal/ui"
)

// logScreen is the log: session.State.Log, newest at the bottom, following
// the end unless the person has scrolled up.
type logScreen struct {
	c      *Controller
	st     *ui.Styles
	back   int // lines scrolled up from the end; 0 follows
	page   int
	wrapW  int
	follow bool
}

func newLogScreen(c *Controller, st *ui.Styles) *logScreen {
	return &logScreen{c: c, st: st, follow: true}
}

func (s *logScreen) Title() string { return "Log" }

func (s *logScreen) lines(w int) []string {
	var out []string
	for _, l := range s.c.St.Log {
		out = append(out, ui.Wrap(ui.Clean(l, 0), max(w, 1))...)
	}
	return out
}

func (s *logScreen) Update(msg tea.Msg) (tui.Screen, tea.Cmd) {
	switch msg := msg.(type) {
	case tui.SizeMsg:
		s.page, s.wrapW = max(msg.H, 1), msg.W
	case tea.KeyMsg:
		n := len(s.lines(s.wrapW))
		switch msg.String() {
		case "k", "up":
			s.back++
		case "j", "down":
			s.back--
		case "pgup", "ctrl+u":
			s.back += max(s.page-1, 1)
		case "pgdown", "ctrl+d":
			s.back -= max(s.page-1, 1)
		case "g", "home":
			s.back = n
		case "G", "end":
			s.back = 0
		}
		s.back = min(max(s.back, 0), max(n-s.page, 0))
	}
	return s, nil
}

func (s *logScreen) View(w, h int) string {
	all := s.lines(w)
	if len(all) == 0 {
		return strings.Join(ui.Wrap(s.st.Dim.Render("Nothing has run yet. A sync, a check or a firmware write logs here as it happens."), w), "\n")
	}
	end := max(len(all)-min(s.back, max(len(all)-h, 0)), 0)
	start := max(end-h, 0)
	return strings.Join(all[start:end], "\n")
}

func (s *logScreen) Keys() ui.Keymap {
	return ui.NewKeymap(ui.Binding{Keys: []string{"j", "down", "k", "up", "g", "G", "pgup", "pgdown"}, Cap: "j/k", Label: "scroll", Group: "Log"})
}

// tracksScreen lists one album's tracks.
type tracksScreen struct {
	st  *ui.Styles
	a   session.Album
	cur cursor
}

func newTracksScreen(st *ui.Styles, a session.Album) *tracksScreen {
	return &tracksScreen{st: st, a: a}
}

func (s *tracksScreen) Title() string { return ui.Clean(s.a.Title, 80) }

func (s *tracksScreen) Update(msg tea.Msg) (tui.Screen, tea.Cmd) {
	switch msg := msg.(type) {
	case tui.SizeMsg:
		s.cur.page = max(msg.H-1, 1)
		s.cur.clamp(len(s.a.TrackList))
	case tea.KeyMsg:
		s.cur.move(msg.String(), len(s.a.TrackList))
	}
	return s, nil
}

func (s *tracksScreen) View(w, h int) string {
	st := s.st
	head := st.Dim.Render(fmt.Sprintf("%d tracks · %s", s.a.Tracks, ui.HumanBytes(s.a.Bytes)))
	if s.a.Copy > 0 {
		head += st.Warn.Render(fmt.Sprintf(" · %d to copy", s.a.Copy))
	}
	lines := []string{ui.Truncate(head, w)}
	if len(s.a.TrackList) == 0 {
		lines = append(lines, st.Dim.Render("No track list read yet."))
		return strings.Join(lines, "\n")
	}
	from, to := s.cur.window(len(s.a.TrackList), max(h-1, 1))
	for i := from; i < to; i++ {
		t := s.a.TrackList[i]
		num := fmt.Sprintf("%2d", t.Number)
		if t.Disc > 1 {
			num = fmt.Sprintf("%d-%02d", t.Disc, t.Number)
		}
		right := st.Dim.Render(fmt.Sprintf(" %s %8s", session.Clock(t.Length), ui.HumanBytes(t.Size)))
		title := ui.Clean(t.Title, 0)
		if title == "" {
			title = ui.Clean(filepath.Base(t.Path), 0)
		}
		line := st.Dim.Render(ui.FitCell(num, 5)) + ui.FitName(title, max(w-5-ui.Width(right), 1)) + right
		if i == s.cur.sel {
			line = selRow(st, line, w)
		}
		lines = append(lines, line)
	}
	return strings.Join(lines, "\n")
}

func (s *tracksScreen) Keys() ui.Keymap {
	return ui.NewKeymap(ui.Binding{Keys: []string{"j", "down", "k", "up", "g", "G", "pgup", "pgdown"}, Cap: "j/k", Label: "move", Group: "Tracks"})
}

// inputScreen asks for one line of text: a folder, a file, a name. enter
// submits, esc backs out. A path box (paths) completes folder names on tab,
// as a shell does, and takes a path dragged in from a file manager (which
// terminals paste quoted, or with its spaces escaped).
type inputScreen struct {
	st     *ui.Styles
	title  string
	hint   string
	text   []rune
	submit func(string) tea.Cmd
	paths  bool
	files  bool     // complete file names too, not only folders
	cands  []string // what tab found when it could not finish the name
}

func newInputScreen(st *ui.Styles, title, hint, value string, submit func(string) tea.Cmd) *inputScreen {
	return &inputScreen{st: st, title: title, hint: hint, text: []rune(value), submit: submit}
}

// newPathScreen is an inputScreen for a folder or file path.
func newPathScreen(st *ui.Styles, title, hint, value string, submit func(string) tea.Cmd) *inputScreen {
	s := newInputScreen(st, title, hint, value, submit)
	s.paths = true
	return s
}

func (s *inputScreen) Title() string    { return s.title }
func (s *inputScreen) Frame() tui.Frame { return tui.FrameDialog }

func (s *inputScreen) Update(msg tea.Msg) (tui.Screen, tea.Cmd) {
	k, ok := msg.(tea.KeyMsg)
	if !ok {
		return s, nil
	}
	if k.Type != tea.KeyTab {
		s.cands = nil
	}
	switch k.Type {
	case tea.KeyEsc:
		return s, tui.PopScreen(s)
	case tea.KeyEnter:
		v := strings.TrimSpace(string(s.text))
		if s.paths {
			v = expandHome(unquotePath(v))
		}
		if v == "" {
			return s, nil
		}
		return s, tea.Sequence(tui.PopScreen(s), s.submit(v))
	case tea.KeyTab:
		if s.paths {
			s.complete()
		}
	case tea.KeyBackspace:
		if len(s.text) > 0 {
			s.text = s.text[:len(s.text)-1]
		}
	case tea.KeyCtrlU:
		s.text = nil
	case tea.KeyRunes, tea.KeySpace:
		if len(s.text) < 4096 {
			s.text = append(s.text, []rune(ui.Clean(string(k.Runes), 0))...)
		}
	}
	return s, nil
}

// complete finishes the last path element from the folders that start
// with it: all of it when one matches, the common part when several do
// (and they are listed under the box).
func (s *inputScreen) complete() {
	// Split what was TYPED, and expand ~ only for reading the folder: head
	// and base then come from the same string. (Splitting the expanded
	// path instead read "~/" as /home/me, whose last element is longer
	// than what was typed, and the slice below went negative.)
	typed := unquotePath(string(s.text))
	if typed == "~" {
		typed = "~" + string(filepath.Separator)
	}
	head, base := filepath.Split(typed)
	dir := expandHome(head)
	if dir == "" {
		dir = "."
	}
	ents, err := os.ReadDir(dir)
	if err != nil {
		return
	}
	var names []string
	for _, e := range ents {
		n := e.Name()
		if !strings.HasPrefix(strings.ToLower(n), strings.ToLower(base)) {
			continue
		}
		if strings.HasPrefix(n, ".") && !strings.HasPrefix(base, ".") {
			continue // hidden, unless asked for
		}
		if isDir(filepath.Join(dir, n), e) {
			names = append(names, n+string(filepath.Separator))
		} else if s.files {
			names = append(names, n)
		}
	}
	if len(names) == 0 {
		return
	}
	common := names[0]
	for _, n := range names[1:] {
		common = commonPrefixFold(common, n)
	}
	if len(names) == 1 {
		s.text = []rune(head + names[0])
		return
	}
	s.text = []rune(head + common)
	s.cands = names
}

func isDir(p string, e os.DirEntry) bool {
	if e.IsDir() {
		return true
	}
	st, err := os.Stat(p) // a symlink to a folder counts
	return err == nil && st.IsDir()
}

func commonPrefixFold(a, b string) string {
	ra, rb := []rune(a), []rune(b)
	n := 0
	for n < len(ra) && n < len(rb) && strings.EqualFold(string(ra[n]), string(rb[n])) {
		n++
	}
	return string(ra[:n])
}

// unquotePath undoes what a terminal does to a dragged-in path: 'quotes',
// "quotes", or backslash-escaped spaces.
func unquotePath(p string) string {
	p = strings.TrimSpace(p)
	if len(p) >= 2 && (p[0] == '\'' || p[0] == '"') && p[len(p)-1] == p[0] {
		return p[1 : len(p)-1]
	}
	if strings.HasPrefix(p, "file://") {
		p = strings.TrimPrefix(p, "file://")
	}
	if filepath.Separator == '/' {
		p = strings.NewReplacer(`\ `, " ", `\(`, "(", `\)`, ")", `\[`, "[", `\]`, "]", `\'`, "'", `\&`, "&").Replace(p)
	}
	return p
}

func (s *inputScreen) View(w, h int) string {
	st := s.st
	bw := min(max(w-4, 20), 72)
	inner := bw - 4
	field := string(s.text)
	if ui.Width(field) > inner-2 { // keep the end, where the cursor is, in view
		r := []rune(field)
		for len(r) > 0 && ui.Width(string(r)) > inner-3 { // by cells: CJK is two
			r = r[1:]
		}
		field = "…" + string(r)
	}
	lines := ui.Wrap(st.Dim.Render(s.hint), inner)
	lines = append(lines, "", st.Bright.Render(field)+st.Key.Render("▏"))
	if len(s.cands) > 0 {
		shown := s.cands
		if len(shown) > 6 {
			shown = shown[:6]
		}
		var c []string
		for _, n := range shown {
			c = append(c, ui.Clean(n, 0))
		}
		more := ""
		if len(s.cands) > len(shown) {
			more = fmt.Sprintf("  … %d more", len(s.cands)-len(shown))
		}
		lines = append(lines, ui.Wrap(st.Dim.Render(strings.Join(c, "   ")+more), inner)...)
	}
	keys := st.Key.Render("enter") + st.Dim.Render(" ok  ") + st.Key.Render("esc") + st.Dim.Render(" cancel  ")
	if s.paths {
		keys += st.Key.Render("tab") + st.Dim.Render(" complete  ")
	}
	keys += st.Key.Render("ctrl+u") + st.Dim.Render(" clear")
	lines = append(lines, "", ui.Truncate(keys, inner))
	box := st.Box(s.title, lines, inner, st.Theme.Accent, true)
	return strings.Join(ui.Clip(box, w), "\n")
}

// Keys: Typing, so letters reach the box rather than the app's shortcuts.
func (s *inputScreen) Keys() ui.Keymap {
	return ui.Keymap{Typing: true, Bindings: []ui.Binding{
		{Keys: []string{"enter"}, Label: "ok", Group: s.title},
		{Keys: []string{"esc"}, Label: "cancel", Group: s.title},
	}}
}

func expandHome(p string) string {
	if p == "~" || strings.HasPrefix(p, "~/") {
		if home, err := os.UserHomeDir(); err == nil {
			return filepath.Join(home, strings.TrimPrefix(p, "~"))
		}
	}
	return p
}
