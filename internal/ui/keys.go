package ui

import (
	"errors"
	"fmt"
	"strings"
	"unicode"

	tea "github.com/charmbracelet/bubbletea"
)

// Binding is one row of a Keymap: the keys, what the bar calls it, what
// help says about it, and what it does. One table drives three things —
// the key handler (Lookup), the key bar (Bar) and the help screen (Help) —
// so the three cannot drift apart the way torrentkit's hand-kept help list
// did.
//
// The convention for letters: lowercase is routine, Capital is heavier or
// destructive (F fix everything, D delete, W write firmware). Danger
// bindings must sit on a capital; Validate enforces it.
type Binding struct {
	Keys    []string       // as tea.KeyMsg.String() spells them: "j", "down", "ctrl+c", "D"
	Cap     string         // what the keycap shows; "" shows the first key, prettified
	Label   string         // the key bar's word or two; "" keeps it off the bar
	Help    string         // the help screen's sentence; "" uses Label
	Group   string         // the help screen's section
	Danger  bool           // destroys or writes something: a capital key, red in help
	Enabled func() bool    // nil: always; false hides it from the bar and Lookup
	Run     func() tea.Cmd // nil: the screen handles the key in its own Update
}

// On reports whether the binding works right now.
func (b Binding) On() bool { return b.Enabled == nil || b.Enabled() }

// Matches reports whether key is one of the binding's keys.
func (b Binding) Matches(key string) bool {
	for _, k := range b.Keys {
		if k == key {
			return true
		}
	}
	return false
}

// CapText is what the keycap says.
func (b Binding) CapText() string {
	if b.Cap != "" {
		return b.Cap
	}
	if len(b.Keys) == 0 {
		return ""
	}
	return PrettyKey(b.Keys[0])
}

// PrettyKey spells a key the way a keycap should: arrows as arrows, " " as
// space.
func PrettyKey(k string) string {
	switch k {
	case "up":
		return "↑"
	case "down":
		return "↓"
	case "left":
		return "←"
	case "right":
		return "→"
	case " ":
		return "space"
	case "shift+tab":
		return "⇧tab"
	}
	return k
}

// IsHeavy reports whether key follows the heavy-action convention: a
// single capital letter.
func IsHeavy(key string) bool {
	r := []rune(key)
	return len(r) == 1 && unicode.IsUpper(r[0])
}

// HelpKey is the key the bar pins to its right edge.
const HelpKey = "?"

// Keymap is an ordered list of bindings. Order matters: Lookup takes the
// first enabled match, so a screen's own keys go before the app's and can
// shadow them; and the bar shows keys in order, so the selection's actions
// go first.
type Keymap struct {
	Bindings []Binding
	// Typing: the screen is taking text (a typed confirmation, a filter
	// box). Printable keys go to the screen, not to the app's shortcuts,
	// so typing "quit" doesn't quit.
	Typing bool
}

// NewKeymap builds a keymap from bindings.
func NewKeymap(bs ...Binding) Keymap { return Keymap{Bindings: bs} }

// Merge is k's bindings, then o's. Typing carries over from either.
func (k Keymap) Merge(o Keymap) Keymap {
	bs := make([]Binding, 0, len(k.Bindings)+len(o.Bindings))
	bs = append(append(bs, k.Bindings...), o.Bindings...)
	return Keymap{Bindings: bs, Typing: k.Typing || o.Typing}
}

// Lookup finds the first enabled binding for key.
func (k Keymap) Lookup(key string) (Binding, bool) {
	for _, b := range k.Bindings {
		if b.Matches(key) && b.On() {
			return b, true
		}
	}
	return Binding{}, false
}

// Validate checks a screen's keymap for the mistakes that are easy to make
// and hard to see: two enabled bindings on one key (the second is dead),
// and a Danger binding on a lowercase letter or digit, where a slip of the
// finger could fire it. Screens call it in tests, not at runtime.
func (k Keymap) Validate() error {
	var errs []error
	seen := map[string]string{}
	for _, b := range k.Bindings {
		if len(b.Keys) == 0 {
			errs = append(errs, fmt.Errorf("binding %q has no keys", b.Label))
		}
		for _, key := range b.Keys {
			if !b.On() {
				continue
			}
			if prev, dup := seen[key]; dup {
				errs = append(errs, fmt.Errorf("key %q is bound twice (%q and %q)", key, prev, b.Label))
			}
			seen[key] = b.Label
			if r := []rune(key); b.Danger && len(r) == 1 && (unicode.IsLower(r[0]) || unicode.IsDigit(r[0])) {
				errs = append(errs, fmt.Errorf("dangerous %q is on the lowercase key %q: use a capital", b.Label, key))
			}
		}
	}
	return errors.Join(errs...)
}

// Keycap draws one key and its label: the key as a cap (bright on muted,
// padded), then the label. The spaces inside and after the cap are
// non-breaking, so a wrapped bar never parts a key from its label.
func Keycap(st *Styles, cap, label string) string {
	nb := func(s string) string { return strings.ReplaceAll(s, " ", " ") }
	return st.KeyCap.Render(nb(" "+cap+" ")) + " " + st.KeyLabel.Render(label)
}

// KeyGap separates one key from the next on a bar.
const KeyGap = "   "

// Keycaps joins key/label pairs as keycaps, for a box that draws its own
// keys (a confirm, a text box).
func Keycaps(st *Styles, pairs ...string) string {
	var out []string
	for i := 0; i+1 < len(pairs); i += 2 {
		out = append(out, Keycap(st, pairs[i], pairs[i+1]))
	}
	return strings.Join(out, KeyGap)
}

// Bar renders the enabled, labelled keys as keycaps on one line of w
// cells, as many as fit in order, with the help key pinned to the right
// edge when the keymap has one. Keys that do nothing right now are not
// shown — a bar is a list of what you can do, not of what the app can do —
// and nor is a binding shadowed by an earlier one on the same key, since
// Lookup would never reach it.
func (k Keymap) Bar(st *Styles, w int) string {
	help := ""
	if b, ok := k.Lookup(HelpKey); ok && b.Label != "" {
		help = Keycap(st, b.CapText(), b.Label)
	}
	room := w
	if help != "" {
		room -= len(KeyGap) + Width(help)
	}
	out := ""
	for _, b := range k.visible() {
		if b.Label == "" || b.Matches(HelpKey) {
			continue
		}
		cand := Keycap(st, b.CapText(), b.Label)
		if out != "" {
			cand = out + KeyGap + cand
		}
		if Width(cand) > room {
			break
		}
		out = cand
	}
	switch {
	case help == "":
		return FitCell(out, w)
	case out == "":
		return Rjust(Truncate(help, w), w)
	}
	return Spread(out, help, w)
}

// visible is the enabled bindings Lookup can reach.
func (k Keymap) visible() []Binding {
	var out []Binding
	for i, ok := range k.reachable() {
		if ok {
			out = append(out, k.Bindings[i])
		}
	}
	return out
}

// reachable says, per binding, whether it is enabled and Lookup can reach
// it: each key goes to its first enabled binding, so a binding all of
// whose keys were taken earlier is shadowed.
func (k Keymap) reachable() []bool {
	taken := map[string]bool{}
	out := make([]bool, len(k.Bindings))
	for i, b := range k.Bindings {
		if !b.On() {
			continue
		}
		for _, key := range b.Keys {
			if !taken[key] {
				taken[key], out[i] = true, true
			}
		}
	}
	return out
}

// Help renders the help table from the same bindings, w×h at most: a
// heading per group in the order groups first appear, then one row per
// binding that has a Label or Help — every key it answers to, then the
// sentence, wrapped under itself. Disabled bindings are listed too (help
// is about what the app can do), but dimmed. When the table is taller than
// h, its end is cut and the last line says how much is missing.
func (k Keymap) Help(st *Styles, w, h int) []string {
	type row struct {
		cap, text string
		b         Binding
	}
	var groups []string
	rows := map[string][]row{}
	capW := 0
	reach := k.reachable()
	for i, b := range k.Bindings {
		if b.On() && !reach[i] {
			continue // shadowed: the key does something else here
		}
		text := b.Help
		if text == "" {
			text = b.Label
		}
		if text == "" {
			continue
		}
		var caps []string
		for _, key := range b.Keys {
			caps = append(caps, PrettyKey(key))
		}
		cap := strings.Join(caps, " ")
		if b.Cap != "" {
			cap = b.Cap
		}
		if _, ok := rows[b.Group]; !ok {
			groups = append(groups, b.Group)
		}
		rows[b.Group] = append(rows[b.Group], row{cap, text, b})
		capW = max(capW, Width(cap))
	}
	capW = min(capW, max(w/3, 4))
	descW := max(w-capW-3, 8)
	var out []string
	for gi, g := range groups {
		if gi > 0 {
			out = append(out, "")
		}
		if g != "" {
			out = append(out, st.Brand.Render(g))
		}
		for _, r := range rows[g] {
			ks, ts := st.Key, st.Text
			switch {
			case !r.b.On():
				ks, ts = st.Dim, st.Dim
			case r.b.Danger:
				ks = st.Bad
			}
			for i, l := range Wrap(r.text, descW) {
				cap := strings.Repeat(" ", capW)
				if i == 0 {
					cap = ks.Render(FitName(r.cap, capW)) // padded before colouring, so it lines up
				}
				out = append(out, " "+cap+"  "+ts.Render(l))
			}
		}
	}
	out = Clip(out, w)
	if h > 0 && len(out) > h {
		missing := len(out) - (h - 1)
		out = append(out[:h-1], st.Dim.Render(Truncate(fmt.Sprintf(" … %d more lines: make the window taller", missing), w)))
	}
	return out
}
