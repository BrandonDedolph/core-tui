package ui

import (
	"strings"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/charmbracelet/x/ansi"
)

// Box draws lines inside a rounded border in colour col, one space of
// padding each side, with title (if any) set into the top border:
//
//	╭─ Title ──────╮
//	│ line         │
//	╰──────────────╯
//
// The box is innerW+4 cells wide. Lines are fitted to innerW, never
// wrapped: the caller decides what a too-long line should lose. A title is
// cleaned of nothing — callers pass their own, already-safe text.
func (s *Styles) Box(title string, lines []string, innerW int, col string, boldTitle bool) []string {
	innerW = max(innerW, 1)
	bc := s.Fg(col)
	tc := s.Dim
	if boldTitle {
		tc = s.Fg(col).Bold(true)
	}
	var top string
	if title == "" || innerW < 4 {
		top = bc.Render("╭" + strings.Repeat("─", innerW+2) + "╮")
	} else {
		title = Truncate(title, innerW-2)
		top = bc.Render("╭─ ") + tc.Render(title) + bc.Render(" "+strings.Repeat("─", max(innerW-1-Width(title), 0))+"╮")
	}
	out := make([]string, 0, len(lines)+2)
	out = append(out, top)
	for _, l := range lines {
		out = append(out, bc.Render("│")+" "+FitCell(l, innerW)+" "+bc.Render("│"))
	}
	return append(out, bc.Render("╰"+strings.Repeat("─", innerW+2)+"╯"))
}

// Panel is a Box of a fixed outer size w×h, the unit the main screens are
// laid out in. The focused panel is the one the keys act on; it gets the
// accent border and a bold title, the others stay muted, so focus is
// visible without colour being the only cue (the title's weight changes
// too).
func (s *Styles) Panel(title string, lines []string, w, h int, focused bool) []string {
	col := s.Theme.Muted
	if focused {
		col = s.Theme.Accent
	}
	if w < 5 || h < 2 { // no room for a frame: just the content
		return Pad(Clip(append([]string(nil), lines...), max(w, 0)), max(h, 0))
	}
	body := Pad(append([]string(nil), lines...), h-2)
	return s.Box(title, body, w-4, col, focused)
}

// OverlayAt splices box over bg starting at line top (top < 0 centres it
// vertically), centred horizontally, keeping what is either side of it. It
// returns exactly H lines of exactly W cells. This is how every popup and
// confirm box is drawn: the screen behind is rendered whole, then cut
// around the box with ansi.Cut so its colours survive on both sides.
func OverlayAt(bg, box []string, W, H, top int) []string {
	lines := Pad(append([]string(nil), bg...), H)
	bw := 0
	for _, l := range box {
		bw = max(bw, Width(l))
	}
	bw = min(bw, W)
	left := max(0, (W-bw)/2)
	if top < 0 {
		top = max(0, (H-len(box))/2)
	}
	for i, b := range box {
		r := top + i
		if r < 0 || r >= H {
			continue
		}
		l := FitCell(lines[r], W)
		b = FitCell(b, bw)
		// the reset stops the left part's open colour bleeding into the box
		lines[r] = FitCell(FitCell(ansi.Cut(l, 0, left), left)+"\x1b[0m"+b+"\x1b[0m"+ansi.Cut(l, left+bw, W), W)
	}
	for i := range lines {
		lines[i] = FitCell(lines[i], W)
	}
	return lines
}

// Dimmed greys out a screen that sits behind a popup: its keys don't work
// while the popup is open, so it mustn't look as if they did. The first
// keep lines (the header) stay as they are, so device state is always
// readable, popup or not.
func (s *Styles) Dimmed(lines []string, keep int) []string {
	out := make([]string, len(lines))
	for i, l := range lines {
		if i < keep {
			out[i] = l
			continue
		}
		out[i] = s.Muted.Render(ansi.Strip(l))
	}
	return out
}

// Popup sizing breakpoints. A frame costs four columns and two rows; below
// BareW×BareH that is too much of the window, so the popup goes bare and
// takes everything under the header. At InsetW and wider the frame is
// inset from the window's edges so the dimmed screen shows round it and
// reads as "behind".
const (
	BareW  = 90
	BareH  = 26
	InsetW = 110
)

// PopupBox is where a popup goes and how much room is inside it.
type PopupBox struct {
	Top            int  // the line its top border (or first line, if Bare) is on
	OuterW, OuterH int  // the frame
	InnerW, InnerH int  // what the screen inside gets, its own bar included
	Bare           bool // no frame: the popup fills the window under the header
}

// PopupLayout sizes a popup for a W×H window whose own bar (behind the
// popup) is barH lines. The header stays in view above it, always.
func PopupLayout(W, H, barH int) PopupBox {
	if W < BareW || H < BareH {
		room := max(H-1, 1)
		return PopupBox{Top: 1, OuterW: W, OuterH: room, InnerW: max(W, 1), InnerH: room, Bare: true}
	}
	pw, ph := W, max(H-1-barH, 3)
	if W >= InsetW {
		pw = W - 6
	}
	return PopupBox{Top: 1, OuterW: pw, OuterH: ph, InnerW: max(pw-4, 1), InnerH: max(ph-2, 1)}
}

// Progress is an eighth-block bar w cells wide: █ for whole cells, ▏…▉ for
// the last partial one, ░ for the track. Eighths make a 30-cell bar move
// visibly every ~0.4%, which is what makes a long firmware write look
// alive. col is the fill colour (accent, or yellow/red for a job in
// trouble); bg, if set, is painted under both so the bar sits in a
// selected row.
func (s *Styles) Progress(frac float64, w int, col, bg string) string {
	if w <= 0 {
		return ""
	}
	frac = max(0, min(1, frac))
	e := int(frac * float64(w) * 8)
	full, rem := e/8, e%8
	fill := strings.Repeat("█", full)
	n := full
	if rem > 0 && n < w {
		fill += string([]rune("▏▎▍▌▋▊▉")[rem-1])
		n++
	}
	on, off := s.Fg(col), s.Muted
	if bg != "" {
		on, off = on.Background(lipgloss.Color(bg)), off.Background(lipgloss.Color(bg))
	}
	return on.Render(fill) + off.Render(strings.Repeat("░", w-n))
}

// Ticker is tea.Tick's shape. Spinner and Notes take one so tests can swap
// in a ticker that answers at once: a real tea.Tick blocks its goroutine
// for the whole interval, which would make a synchronous test driver sleep.
type Ticker func(time.Duration, func(time.Time) tea.Msg) tea.Cmd

// SpinMsg moves a Spinner on one frame.
type SpinMsg struct{}

// NerdSpin is a circle filling a quarter at a time (Nerd Font's
// circle-slice icons, U+F0A9F…). Not ◐◓◑◒: JetBrains Mono lacks them and
// they fall back to a taller CJK font; not braille: it sits above the text
// line. The glyphs are a little wider than a cell, so a space always
// follows one.
var NerdSpin = []string{"\U000F0A9F", "\U000F0AA1", "\U000F0AA3", "\U000F0AA5"}

// ASCIISpin is for terminals without a Nerd Font (a TTY, a plain SSH
// client).
var ASCIISpin = []string{"|", "/", "-", "\\"}

// Spinner is a frame counter that only ticks while something on screen
// spins. There are no idle redraws: an always-on ticker repaints the
// terminal several times a second for nothing, which is exactly the kind of
// background churn that once made games on this machine stutter.
type Spinner struct {
	Frames   []string
	Interval time.Duration
	Tick     Ticker
	frame    int
	armed    bool // a SpinMsg is on its way; don't send another (ticks would stack)
}

// NewSpinner returns the Nerd Font spinner, or the ASCII one.
func NewSpinner(ascii bool) *Spinner {
	f := NerdSpin
	if ascii {
		f = ASCIISpin
	}
	return &Spinner{Frames: f, Interval: 150 * time.Millisecond, Tick: tea.Tick}
}

// Ensure starts the spinner if something is spinning and it isn't already
// running. Call it after every Update with "is anything spinning now"; it
// returns nil whenever there is nothing to do.
func (sp *Spinner) Ensure(spinning bool) tea.Cmd {
	if sp.armed || !spinning {
		return nil
	}
	sp.armed = true
	return sp.Tick(sp.Interval, func(time.Time) tea.Msg { return SpinMsg{} })
}

// Update handles a SpinMsg: it moves a frame on and re-arms while
// spinning is still true. ok is false for every other message.
func (sp *Spinner) Update(msg tea.Msg, spinning bool) (ok bool, cmd tea.Cmd) {
	if _, is := msg.(SpinMsg); !is {
		return false, nil
	}
	sp.armed = false
	if !spinning {
		return true, nil
	}
	sp.frame = (sp.frame + 1) % len(sp.Frames)
	return true, sp.Ensure(true)
}

// View is the current frame.
func (sp *Spinner) View() string { return sp.Frames[sp.frame%len(sp.Frames)] }

// Running reports whether a tick is outstanding (for tests).
func (sp *Spinner) Running() bool { return sp.armed }
