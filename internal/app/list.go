package app

import (
	"github.com/charmbracelet/lipgloss"

	"github.com/BrandonDedolph/core-tui/internal/ui"
)

// cursor is a list's selection and scroll. The list's length is passed in
// (the rows live in session.State, not here), and Update clamps to it, so
// a model that shrank under the cursor never indexes past its end.
type cursor struct {
	sel, top int
	page     int // rows on screen, from the last SizeMsg
}

// move handles the list keys; it reports whether k was one.
func (c *cursor) move(k string, n int) bool {
	switch k {
	case "j", "down":
		c.sel++
	case "k", "up":
		c.sel--
	case "pgdown", "ctrl+d":
		c.sel += max(c.page-1, 1)
	case "pgup", "ctrl+u":
		c.sel -= max(c.page-1, 1)
	case "g", "home":
		c.sel = 0
	case "G", "end":
		c.sel = n - 1
	default:
		return false
	}
	c.clamp(n)
	return true
}

// clamp keeps the selection in range and on screen.
func (c *cursor) clamp(n int) {
	c.sel = min(max(c.sel, 0), max(n-1, 0))
	if c.page < 1 {
		c.page = 1
	}
	if c.sel < c.top {
		c.top = c.sel
	}
	if c.sel >= c.top+c.page {
		c.top = c.sel - c.page + 1
	}
	c.top = min(max(c.top, 0), max(n-c.page, 0))
}

// window is the visible slice [from, to) of n rows at height h, computed
// without touching the cursor (View may not change anything).
func (c cursor) window(n, h int) (from, to int) {
	top := c.top
	if c.sel < top {
		top = c.sel
	}
	if c.sel >= top+h {
		top = c.sel - h + 1
	}
	top = min(max(top, 0), max(n-h, 0))
	return top, min(top+h, n)
}

// selRow paints a selected row: the theme's selection background, with
// the line padded to the full width so the bar reads as a bar.
func selRow(st *ui.Styles, line string, w int) string {
	return lipgloss.NewStyle().Background(lipgloss.Color(st.Theme.Sel)).Render(ui.FitCell(line, w))
}
