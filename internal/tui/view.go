package tui

import (
	"strings"

	"github.com/charmbracelet/x/ansi"

	"github.com/BrandonDedolph/core-tui/internal/ui"
)

// layout is how a window's height is shared out on a main screen:
//
//	header   1 line, always line 0
//	tabs     the tab row
//	gap      a blank line under it, when there is room
//	body     the current tab
//	bar      note line, blank, keys — always at the bottom
type layout struct{ tabs, gap, body, bar int }

// barMin is the bar's usual height: a note line, a blank line, the keys.
const barMin = 3

// layoutFor shares out H lines. Small windows lose the gap first, then
// the bar's note line and blank, then the tab row; the header and the
// keys stay to the last.
func layoutFor(H int) layout {
	l := layout{tabs: 1, bar: barMin}
	if H >= 16 {
		l.gap = 1
	}
	if H < 8 {
		l.bar = 1
	}
	if H < 4 {
		l.tabs = 0
	}
	l.body = max(H-1-l.tabs-l.gap-l.bar, 0)
	return l
}

// View draws the app. It is a pure function of the model and m.w×m.h:
// everything it needs was settled in Update.
func (m *Model) View() string {
	if m.w <= 0 || m.h <= 0 {
		return ""
	}
	return strings.Join(m.render(m.w, m.h), "\n")
}

// render is View as lines, exactly H of them, none wider than W.
func (m *Model) render(W, H int) []string {
	if len(m.stack) == 0 {
		return ui.Clip(m.mainLines(W, H, true), W)
	}
	// Popup: the main screen without its note (the popup has its own),
	// greyed out except for the header, with the popup over it.
	bg := m.st.Dimmed(m.mainLines(W, H, false), 1)
	top := m.stack[len(m.stack)-1]
	var out []string
	switch frameOf(top) {
	case FrameDialog:
		box := splitLines(top.View(W, max(H-1, 1)))
		room := H - 1 - layoutFor(H).bar
		out = ui.OverlayAt(bg, box, W, H, max(1, 1+(room-len(box))/2))
	default:
		out = m.popup(bg, top, W, H)
	}
	return ui.Clip(ui.Pad(out, H), W)
}

// mainLines is the main screen: header, tabs, the current tab, the bar.
// live is false when it is the backdrop of a popup: its note line is
// left out, since the popup shows the notes itself.
func (m *Model) mainLines(W, H int, live bool) []string {
	l := layoutFor(H)
	lines := []string{m.header(W)}
	if l.tabs > 0 {
		lines = append(lines, ui.Tabs(m.st, TabNames[:], m.tab, W))
	}
	if l.gap > 0 {
		lines = append(lines, "")
	}
	body := splitLines(m.tabs[m.tab].View(W, l.body))
	lines = append(lines, ui.Pad(ui.Clip(body, W), l.body)...)
	// a backdrop's bar shows what will work once the popup closes
	keys := m.tabs[m.tab].Keys().Merge(m.keysFor(nil))
	lines = append(lines, m.bar(keys, W, l.bar, live)...)
	return ui.Pad(lines, H)
}

// bar is the main screen's foot: the note line, a blank line, the keys,
// indented one cell, h lines (1: keys only). The note is left out of a
// backdrop; on a live main screen esc dismisses it, so it says so.
func (m *Model) bar(keys ui.Keymap, w, h int, showNote bool) []string {
	iw := max(w-2, 1)
	k := " " + keys.Bar(m.st, iw)
	if h <= 1 {
		return []string{k}
	}
	note := ""
	if showNote {
		note = " " + m.notes.Line(m.st, iw, true)
	}
	return append(ui.Pad([]string{note}, h-1), k)
}

// header is line 0: ◆ core and the current tab on the left, device
// health and extras on the right (see ui.Header for how it degrades).
func (m *Model) header(W int) string {
	short := " " + m.st.Brand.Render("◆ ") + m.st.Title.Render("core")
	full := short + m.st.Dim.Render("  "+m.tabs[m.tab].Title())
	return ui.Header(m.st, full, short, m.status, W)
}

// popupContent is the size a popup's screen gets for its own View: the
// inside of the frame, less its bar (and, when bare, its title line).
// Update sends it as a SizeMsg; render uses the same numbers, so the two
// can't disagree.
func (m *Model) popupContent(W, H int, f Frame) (w, h int) {
	if f == FrameDialog {
		return W, max(H-1, 1)
	}
	pb := ui.PopupLayout(W, H, layoutFor(H).bar)
	w, h = pb.InnerW, pb.InnerH-popBar(pb)
	if pb.Bare {
		w, h = w-2, h-1 // indented a cell each side, like the main screen's bar; and the title line
	}
	return max(w, 1), max(h, 1)
}

// popBar is a popup's own bar height.
func popBar(pb ui.PopupBox) int {
	if pb.InnerH < 10 {
		return 1
	}
	return barMin
}

// popup draws a full or compact popup over bg: its screen at the size
// popupContent gave it, then its own bar at its foot, in an accent frame
// with its title in the border — or, in a small window, bare under the
// header with its title as the first line.
func (m *Model) popup(bg []string, top Screen, W, H int) []string {
	pb := ui.PopupLayout(W, H, layoutFor(H).bar)
	cw, ch := m.popupContent(W, H, frameOf(top))
	lines := splitLines(top.View(cw, ch))
	for len(lines) > 0 && strings.TrimSpace(ansi.Strip(lines[len(lines)-1])) == "" {
		lines = lines[:len(lines)-1] // no trailing blanks: compact boxes shrink to fit
	}
	for i, l := range lines {
		lines[i] = ui.Truncate(l, cw) // cut, and say so
	}
	if len(lines) > ch {
		lines = append(lines[:max(ch-1, 0)], m.st.Dim.Render("…"))
	}
	keys := top.Keys().Merge(m.appKeys())
	compact := frameOf(top) == FrameCompact && !pb.Bare
	iw := cw
	if compact {
		widest := ui.Width(keys.Bar(m.st, 1<<10)) // the bar's natural width: keys shouldn't be cut to fit
		for _, l := range lines {
			widest = max(widest, ui.Width(strings.TrimRight(ansi.Strip(l), " ")))
		}
		iw = min(cw, widest+1)
		lines = append(lines, "") // its bar starts with a note line that may be blank: keep the content off it
	} else {
		lines = ui.Pad(lines, ch)
	}
	lines = append(lines, m.popupBar(keys, iw, popBar(pb))...)
	if pb.Bare {
		out := []string{m.st.Brand.Render(ui.Truncate(top.Title(), iw))}
		out = append(out, lines...)
		for i, l := range out {
			out[i] = " " + ui.FitCell(l, iw) + " "
		}
		return ui.OverlayAt(bg, out, W, H, pb.Top)
	}
	box := m.st.Box(top.Title(), lines, iw, m.st.Theme.Accent, true)
	at := pb.Top
	if compact { // centred in the room between the header and the bar
		at = max(1, 1+(H-1-layoutFor(H).bar-len(box))/2)
	}
	return ui.OverlayAt(bg, box, W, H, at)
}

// popupBar is a popup's own bar: its notes, a blank, its keys.
func (m *Model) popupBar(keys ui.Keymap, w, h int) []string {
	k := keys.Bar(m.st, w)
	if h <= 1 {
		return []string{k}
	}
	return append(ui.Pad([]string{m.notes.Line(m.st, w, false)}, h-1), k)
}

func splitLines(s string) []string {
	if s == "" {
		return nil
	}
	return strings.Split(s, "\n")
}
