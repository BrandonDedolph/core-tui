package ui

import (
	"fmt"
	"regexp"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/charmbracelet/lipgloss"
	"github.com/charmbracelet/x/ansi"
)

// Width is a string's width in terminal cells, escape codes not counted.
func Width(s string) int { return lipgloss.Width(s) }

// isHidden reports characters that must never reach the terminal from
// outside text: C0/C1 controls and DEL (cursor moves, screen clears, the
// 8-bit CSI), the bidirectional overrides and isolates that make
// "evil‮3pm.exe" read as something else, and the line and paragraph
// separators that would break a row in two.
func isHidden(r rune) bool {
	switch {
	case r < 0x20, r == 0x7f, r >= 0x80 && r <= 0x9f:
		return true
	case r == 0x200e, r == 0x200f, r == 0x061c, r >= 0x202a && r <= 0x202e, r >= 0x2066 && r <= 0x2069:
		return true
	case r == 0x2028, r == 0x2029:
		return true
	}
	return false
}

// Clean makes untrusted text safe to draw: tags read off an iPod or a music
// folder, file names, a release's notes, an error from a backend. Whole
// escape sequences go first (so "Album\x1b[2J" shows as "Album", not
// "Album[2J"), then any control or direction character left over. The
// result is valid UTF-8 of at most max characters, with … where it was cut;
// max <= 0 means no limit.
//
// Clean is for text that is about to be styled. Never pass styled text
// through it: it strips the styling too, by design.
func Clean(s string, max int) string {
	s = ansi.Strip(strings.ToValidUTF8(s, ""))
	out := make([]rune, 0, utf8.RuneCountInString(s))
	for _, r := range s {
		switch {
		case r == '\t':
			out = append(out, ' ') // a tab's width depends on the column: a space is honest
		case !isHidden(r):
			out = append(out, r)
		}
	}
	if max > 0 && len(out) > max {
		out = append(out[:max-1], '…')
	}
	return string(out)
}

// FitCell truncates a (possibly styled) string to exactly w cells and pads
// it with spaces, so columns line up whatever is in them. No ellipsis: use
// it for cells that are already short, and Truncate for names.
func FitCell(s string, w int) string {
	if w <= 0 {
		return ""
	}
	if Width(s) > w {
		s = ansi.Truncate(s, w, "")
	}
	return s + strings.Repeat(" ", w-Width(s))
}

// Truncate cuts a (possibly styled) string to at most w cells, ending in …
// where it was cut so the reader knows there was more.
func Truncate(s string, w int) string {
	switch {
	case w <= 0:
		return ""
	case Width(s) <= w:
		return s
	case w == 1:
		return "…"
	}
	return ansi.Truncate(s, w, "…")
}

// FitName is Truncate then padded to w: a name column.
func FitName(s string, w int) string { return FitCell(Truncate(s, w), w) }

// Rjust right-aligns s in w cells (numbers, sizes, times).
func Rjust(s string, w int) string { return strings.Repeat(" ", max(w-Width(s), 0)) + s }

// Spread puts left and right at the two ends of w cells. When both don't
// fit, left wins and is cut: callers put what must survive on the left, or
// drop parts of right before calling (see Header).
func Spread(left, right string, w int) string {
	if gap := w - Width(left) - Width(right); gap >= 1 {
		return left + strings.Repeat(" ", gap) + right
	}
	return FitCell(left, w)
}

// Clip hard-cuts every line to w cells. It is the last thing a View does:
// whatever went wrong upstream, a line wider than the window never reaches
// Bubble Tea.
func Clip(lines []string, w int) []string {
	for i, l := range lines {
		if Width(l) > w {
			lines[i] = ansi.Truncate(l, max(w, 0), "")
		}
	}
	return lines
}

// Pad grows lines to h with blank lines, or cuts them to h.
func Pad(lines []string, h int) []string {
	h = max(h, 0)
	for len(lines) < h {
		lines = append(lines, "")
	}
	return lines[:h]
}

var sgrRE = regexp.MustCompile("\x1b\\[[0-9;:]*m")

// Wrap wraps a (possibly styled) string to w cells and carries its colours
// onto each new line, so every line stands alone. That matters because
// Bubble Tea redraws only the lines that changed: a line that relied on the
// previous line's open colour would lose it the first time it was redrawn
// on its own. Words longer than w are broken.
func Wrap(s string, w int) []string {
	w = max(w, 1)
	lines := strings.Split(ansi.Wrap(s, w, ""), "\n")
	var active []string
	for i, l := range lines {
		pre := strings.Join(active, "")
		for _, c := range sgrRE.FindAllString(l, -1) {
			if c == "\x1b[0m" || c == "\x1b[m" {
				active = active[:0]
			} else {
				active = append(active, c)
			}
		}
		if len(active) > 0 {
			l += "\x1b[0m"
		}
		lines[i] = Clip([]string{pre + l}, w)[0]
	}
	return lines
}

// HumanBytes is a size the way a person reads it: 1.5 KiB, 29.8 GiB.
func HumanBytes(n int64) string {
	const unit = 1024
	if n < unit {
		return fmt.Sprintf("%d B", n)
	}
	div, exp := int64(unit), 0
	for m := n / unit; m >= unit && exp < 4; m /= unit {
		div *= unit
		exp++
	}
	return fmt.Sprintf("%.1f %ciB", float64(n)/float64(div), "KMGTP"[exp])
}

// HumanDur is an elapsed time at the precision that matters at that
// length: seconds for a step, minutes for a sync, hours for an overnight art
// fetch.
func HumanDur(d time.Duration) string {
	switch {
	case d < time.Minute:
		return fmt.Sprintf("%ds", int(d.Seconds()))
	case d < time.Hour:
		return fmt.Sprintf("%dm %02ds", int(d.Minutes()), int(d.Seconds())%60)
	case d < 48*time.Hour:
		return fmt.Sprintf("%dh %02dm", int(d.Hours()), int(d.Minutes())%60)
	}
	return fmt.Sprintf("%dd %dh", int(d.Hours())/24, int(d.Hours())%24)
}
