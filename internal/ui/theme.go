// Package ui is core-tui's drawing kit: the theme, ANSI-aware text
// fitting, panels and popups, notes, the keymap that drives the key bar
// and help, and confirm boxes. It knows nothing about iPods or about
// core-lib/session — screens are built from it, not into it — so it can be
// tested with plain strings and sizes.
//
// Two rules run through every function here. Nothing reads the terminal
// size: callers pass widths and heights in, so a View is a pure function of
// its inputs and the size-sweep test can render any size it likes. And
// every rendered line comes back no wider than it was asked to be, because
// one overlong line makes Bubble Tea's line-by-line redraw smear the whole
// screen.
package ui

import (
	"io"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/charmbracelet/lipgloss"
)

// Theme is the palette by role, not by hue, so a screen asks for "accent"
// or "red" and Omarchy's theme decides what that looks like. Values are
// anything lipgloss.Color takes: "#rrggbb", or an ANSI index such as "12".
type Theme struct {
	Bg, Sel, Muted, Fg, FgDim, FgBright, Accent, Red, Yellow, Green string
}

// TokyoNight fills the roles a colors.toml leaves out. It is only used when
// a theme file exists at all: a partial Omarchy theme is still a hex theme,
// and mixing hex with the terminal's ANSI palette would clash.
var TokyoNight = Theme{Bg: "#1a1b26", Sel: "#292e42", Muted: "#414868", Fg: "#a9b1d6",
	FgDim: "#565f89", FgBright: "#c0caf5", Accent: "#7aa2f7", Red: "#f7768e", Yellow: "#e0af68", Green: "#9ece6a"}

// ANSI is the theme with no Omarchy: the terminal's own 16 colours, which
// already suit its background, light or dark.
var ANSI = Theme{Bg: "0", Sel: "4", Muted: "8", Fg: "7", FgDim: "8", FgBright: "15", Accent: "12", Red: "9", Yellow: "11", Green: "10"}

// ThemePath is where Omarchy keeps the current theme's colours. It honours
// XDG_STATE_HOME the way Omarchy does.
func ThemePath() string {
	dir := os.Getenv("XDG_STATE_HOME")
	if dir == "" {
		home, _ := os.UserHomeDir()
		dir = filepath.Join(home, ".local", "state")
	}
	return filepath.Join(dir, "omarchy", "current", "theme", "colors.toml")
}

// tomlColour is the one line shape colors.toml uses. A regexp rather than a
// TOML parser: the file is flat, and a dependency for ten keys is not worth
// it.
var tomlColour = regexp.MustCompile(`^\s*([a-z_]+)\s*=\s*"(#[0-9a-fA-F]{6})"`)

// LoadTheme reads the colors.toml at path (ThemePath() in the app, a temp
// file in tests). Anything wrong with the file — missing, a directory, a
// FIFO — means ANSI, never an error: a theme is not worth refusing to start.
func LoadTheme(path string) Theme {
	b, err := readCapped(path, 1<<16)
	if err != nil {
		return ANSI
	}
	t := TokyoNight
	vals := map[string]string{}
	for _, l := range strings.Split(string(b), "\n") {
		if g := tomlColour.FindStringSubmatch(l); g != nil {
			vals[g[1]] = g[2]
		}
	}
	for k, p := range map[string]*string{"background": &t.Bg, "selection": &t.Sel,
		"muted": &t.Muted, "foreground": &t.Fg, "dark_foreground": &t.FgDim, "bright_foreground": &t.FgBright,
		"accent": &t.Accent, "red": &t.Red, "yellow": &t.Yellow, "green": &t.Green} {
		if v, ok := vals[k]; ok {
			*p = v
		}
	}
	return t
}

// readCapped reads at most n bytes of a regular file, so a theme path
// pointed at /dev/zero or a pipe cannot hang or balloon startup.
func readCapped(path string, n int64) ([]byte, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	if st, err := f.Stat(); err != nil || !st.Mode().IsRegular() {
		return nil, os.ErrInvalid
	}
	return io.ReadAll(io.LimitReader(f, n))
}

// Styles are the theme turned into lipgloss styles, built once and passed
// to whatever draws. Not package globals (torrentkit's were): two models in
// one test process can then use two themes without stepping on each other.
type Styles struct {
	Theme Theme

	Brand    lipgloss.Style // ◆ and popup titles: accent, bold
	Title    lipgloss.Style // a screen's own title: bright, bold
	Text     lipgloss.Style // ordinary text
	Bright   lipgloss.Style // values worth reading first
	Dim      lipgloss.Style // labels, help text, separators
	Muted    lipgloss.Style // idle borders, rules, the dimmed backdrop
	OK       lipgloss.Style // done, clean
	Warn     lipgloss.Style // busy, attention
	Bad      lipgloss.Style // errors, danger: red and bold, never red alone
	Key      lipgloss.Style // a key named in running text
	KeyCap   lipgloss.Style // the keycap on the key bar
	KeyLabel lipgloss.Style // what the keycap does
	PillOn   lipgloss.Style // the active tab or toggle
	PillOff  lipgloss.Style // the others
}

// NewStyles builds the styles for t.
func NewStyles(t Theme) *Styles {
	c := func(s string) lipgloss.Color { return lipgloss.Color(s) }
	fg := func(s string) lipgloss.Style { return lipgloss.NewStyle().Foreground(c(s)) }
	return &Styles{
		Theme:    t,
		Brand:    fg(t.Accent).Bold(true),
		Title:    fg(t.FgBright).Bold(true),
		Text:     fg(t.Fg),
		Bright:   fg(t.FgBright),
		Dim:      fg(t.FgDim),
		Muted:    fg(t.Muted),
		OK:       fg(t.Green),
		Warn:     fg(t.Yellow),
		Bad:      fg(t.Red).Bold(true),
		Key:      fg(t.Accent).Bold(true),
		KeyCap:   fg(t.FgBright).Background(c(t.Muted)).Bold(true),
		KeyLabel: fg(t.Fg),
		PillOn:   fg(t.Bg).Background(c(t.Accent)).Bold(true),
		PillOff:  fg(t.FgDim),
	}
}

// Fg is a one-off style in a theme colour, for the rare cell no named
// style covers (a row's status word, a bar's fill).
func (s *Styles) Fg(col string) lipgloss.Style {
	return lipgloss.NewStyle().Foreground(lipgloss.Color(col))
}
