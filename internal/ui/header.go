package ui

import (
	"strconv"
	"strings"

	"github.com/charmbracelet/x/ansi"
)

// Segment is one piece of the header's right side, already styled.
// Keep segments are the device's health — "✗ iPod not found", "◌ writing
// firmware" — and are never dropped; the rest are extras, dropped as the
// window narrows.
type Segment struct {
	Text string
	Keep bool
}

// Header lays out the one-line header: full (or short, or nothing) on the
// left, segments on the right. It degrades in a fixed order as w shrinks:
//
//  1. extras are added most-important-first, each only if it still fits
//     beside short (so the first one listed is the last one to go);
//  2. the left side shortens from full to short, then disappears;
//  3. in a window too narrow even for the Keep segments, they are cut from
//     the left so their ends — usually the verdict — stay visible.
//
// Keep segments sit at the right edge in the order given; extras grow
// leftwards from them.
func Header(st *Styles, full, short string, segs []Segment, w int) string {
	if w <= 0 {
		return ""
	}
	sep := st.Dim.Render("  ·  ")
	var keep []string
	for _, s := range segs {
		if s.Keep {
			keep = append(keep, s.Text)
		}
	}
	right := strings.Join(keep, sep)
	for _, s := range segs {
		if s.Keep {
			continue
		}
		c := s.Text
		if right != "" {
			c += sep + right
		}
		if Width(c)+Width(short)+2 <= w {
			right = c
		}
	}
	if right != "" {
		right += " "
	}
	rw := Width(right)
	switch {
	case rw+Width(full)+2 <= w:
		return Spread(full, right, w)
	case rw+Width(short)+2 <= w:
		return Spread(short, right, w)
	case rw > w:
		return ansi.TruncateLeft(right, rw-w, "")
	}
	return Rjust(right, w) // health wins over the name
}

// Tabs draws the tab row: each tab as "N Name", the active one as an
// accent pill, the others dim. It shrinks in steps rather than cutting a
// name mid-word: full names, then names without numbers, then just the
// active tab's name. The numbers are the keys that jump to a tab, so they
// go only when there is no room for them.
func Tabs(st *Styles, names []string, active, w int) string {
	render := func(numbered bool) string {
		parts := make([]string, len(names))
		for i, n := range names {
			label := n
			if numbered {
				label = strconv.Itoa(i+1) + " " + n
			}
			if i == active {
				parts[i] = st.PillOn.Render(" " + label + " ")
			} else {
				parts[i] = st.PillOff.Render(" " + label + " ")
			}
		}
		return " " + strings.Join(parts, st.Dim.Render("·"))
	}
	for _, numbered := range []bool{true, false} {
		if s := render(numbered); Width(s) <= w {
			return s
		}
	}
	if active >= 0 && active < len(names) {
		return FitCell(" "+st.PillOn.Render(" "+names[active]+" "), w)
	}
	return ""
}
