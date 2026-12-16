package ui

import (
	"strings"

	tea "github.com/charmbracelet/bubbletea"
)

// Choice is one answer a Confirm accepts. Its key and label are data, so
// the box shows exactly the keys that work: "D delete the album" on one
// box, "enter write · esc cancel" on another — never a hard-coded
// "enter stop" on a box that doesn't stop anything.
type Choice struct {
	Key    string // as tea.KeyMsg.String() spells it; a Danger choice uses a capital
	Label  string
	Danger bool
}

// Row is one line of a Confirm's card: what is about to happen, as
// label/value pairs ("device  Brandon's iPod", "firmware  Core 0.9.2").
type Row struct{ Label, Value string }

// CancelKey always cancels a Confirm, whatever its choices.
const CancelKey = "esc"

// Confirm is a question box. It holds no callbacks: Update says which key
// was chosen, and the screen that opened it decides what that means. That
// keeps it a value that can be built in a test and checked by eye.
//
// With Word set it is a typed confirmation, for writes that can't be
// undone (firmware): enter is refused until the user has typed Word
// exactly. A capital key is a speed bump; typing "write" is a stop.
type Confirm struct {
	Title   string
	Body    []string // paragraphs; wrapped to the box
	Rows    []Row
	Choices []Choice
	Word    string // non-empty: enter needs this typed first
	typed   string
}

// Typed is what has been typed so far.
func (c *Confirm) Typed() string { return c.typed }

// Ready reports whether enter would be accepted now.
func (c *Confirm) Ready() bool { return c.Word == "" || c.typed == c.Word }

// Danger reports whether any choice is dangerous (the box is drawn red
// rather than yellow).
func (c *Confirm) Danger() bool {
	for _, ch := range c.Choices {
		if ch.Danger {
			return true
		}
	}
	return c.Word != ""
}

// Update feeds one key to the box. done is true when the box should
// close; key is then the chosen Choice's key, or CancelKey. Keys that
// aren't choices are ignored (a stray j must not answer a question).
func (c *Confirm) Update(k tea.KeyMsg) (key string, done bool) {
	s := k.String()
	if s == CancelKey {
		return CancelKey, true
	}
	if c.Word != "" {
		switch {
		case k.Type == tea.KeyBackspace:
			if r := []rune(c.typed); len(r) > 0 {
				c.typed = string(r[:len(r)-1])
			}
			return "", false
		case k.Type == tea.KeyRunes || k.Type == tea.KeySpace:
			// enough to see a typo, not a paste bomb
			if r := []rune(c.typed + Clean(string(k.Runes), 0)); len(r) <= len([]rune(c.Word))+8 {
				c.typed = string(r)
			}
			return "", false
		case s == "enter" && !c.Ready():
			return "", false
		}
	}
	for _, ch := range c.Choices {
		if ch.Key == s {
			return s, true
		}
	}
	return "", false
}

// Keymap is the box's choices as bindings (plus esc, if no choice is on
// it), for the app's bar and help. Typing is set for a typed confirmation,
// so letters reach the box rather than the app's shortcuts.
func (c *Confirm) Keymap() Keymap {
	var bs []Binding
	hasCancel := false
	for _, ch := range c.Choices {
		ch := ch
		b := Binding{Keys: []string{ch.Key}, Label: ch.Label, Danger: ch.Danger, Group: c.Title}
		if ch.Key == "enter" && c.Word != "" {
			b.Enabled = c.Ready
		}
		bs = append(bs, b)
		hasCancel = hasCancel || ch.Key == CancelKey
	}
	if !hasCancel {
		bs = append(bs, Binding{Keys: []string{CancelKey}, Label: "cancel", Group: c.Title})
	}
	return Keymap{Bindings: bs, Typing: c.Word != ""}
}

// keyLine is the box's own keycaps: every choice, then cancel.
func (c *Confirm) keyLine(st *Styles) string {
	var parts []string
	hasCancel := false
	for _, ch := range c.Choices {
		cs := st.KeyLabel
		if ch.Danger {
			cs = st.Bad
		}
		label := ch.Label
		if ch.Key == "enter" && !c.Ready() {
			cs, label = st.Dim, ch.Label+" (type "+c.Word+" first)"
		}
		parts = append(parts, st.KeyCap.Render(strings.ReplaceAll(" "+PrettyKey(ch.Key)+" ", " ", " "))+" "+cs.Render(label))
		hasCancel = hasCancel || ch.Key == CancelKey
	}
	if !hasCancel {
		parts = append(parts, Keycap(st, CancelKey, "cancel"))
	}
	return strings.Join(parts, KeyGap)
}

// View draws the box at most w wide and h tall. When h is short, the body
// gives way first (blank lines, then its end, marked …): the title, the
// typed field and the keys always survive, because a question that has
// lost its way out is worse than one that has lost its explanation.
func (c *Confirm) View(st *Styles, w, h int) []string {
	bw := min(w, 64)
	inner := max(bw-4, 4)
	col := st.Theme.Yellow
	if c.Danger() {
		col = st.Theme.Red
	}

	var body []string
	for i, p := range c.Body {
		if i > 0 {
			body = append(body, "")
		}
		body = append(body, Wrap(st.Text.Render(p), inner)...)
	}
	if len(c.Rows) > 0 {
		lw := 0
		for _, r := range c.Rows {
			lw = max(lw, Width(r.Label))
		}
		lw = min(lw+2, inner/2)
		if len(body) > 0 {
			body = append(body, "")
		}
		for _, r := range c.Rows {
			body = append(body, st.Dim.Render(FitName(r.Label, lw))+st.Bright.Render(Truncate(r.Value, inner-lw)))
		}
	}
	var foot []string
	if c.Word != "" {
		field := st.Dim.Render("type ") + st.Key.Render(c.Word) + st.Dim.Render(" to confirm: ")
		typed := st.Bright.Render(c.typed + "▏")
		if c.Ready() {
			typed = st.OK.Render(c.typed + " ✓")
		}
		foot = append(foot, Truncate(field+typed, inner))
	}
	keys := Wrap(c.keyLine(st), inner)

	// title is in the border; 2 border lines, and a blank between sections
	room := h - 2
	fixed := len(foot) + len(keys)
	gaps := 0
	if len(body) > 0 {
		gaps++
	}
	if len(foot) > 0 {
		gaps++
	}
	if room < fixed+gaps+len(body) { // squeeze: blank lines go first
		var tight []string
		for _, l := range body {
			if strings.TrimSpace(l) != "" {
				tight = append(tight, l)
			}
		}
		body, gaps = tight, 0
	}
	if over := fixed + gaps + len(body) - room; over > 0 && len(body) > 0 {
		keep := max(len(body)-over-1, 0)
		body = append(body[:keep], st.Dim.Render("…"))
		if fixed+len(body) > room {
			body = nil
		}
	}
	var lines []string
	lines = append(lines, body...)
	if len(foot) > 0 {
		if gaps > 0 && len(lines) > 0 {
			lines = append(lines, "")
		}
		lines = append(lines, foot...)
	}
	if gaps > 0 && len(lines) > 0 {
		lines = append(lines, "")
	}
	lines = append(lines, keys...)
	if h < 3 || w < 8 { // no room for a frame: the keys alone, at least
		return Pad(Clip(keys, max(w, 0)), max(min(h, len(keys)), 0))
	}
	if len(lines) > h-2 {
		lines = lines[len(lines)-(h-2):] // keep the end: the keys
	}
	return Clip(st.Box(c.Title, lines, inner, col, true), w)
}

// Line is the one-line form, for a question asked in a bar rather than a
// box: "Drop this album?   y drop   D delete files   esc cancel".
func (c *Confirm) Line(st *Styles) string {
	return st.Warn.Render(c.Title) + KeyGap + c.keyLine(st)
}
