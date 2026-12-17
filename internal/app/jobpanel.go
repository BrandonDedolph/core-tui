package app

import (
	"fmt"
	"strings"
	"time"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/BrandonDedolph/core-tui/internal/tui"
	"github.com/BrandonDedolph/core-tui/internal/ui"
)

// withJob puts the running job's progress panel on top of a tab. A copy can
// take minutes and is the thing the person is waiting on; it belongs on
// whatever tab they are looking at, not in one line at the foot.
type withJob struct {
	tui.Screen
	c  *Controller
	st *ui.Styles
}

func (s *withJob) Update(msg tea.Msg) (tui.Screen, tea.Cmd) {
	if m, ok := msg.(tui.SizeMsg); ok {
		// the tab's own lists page by what is left under the panel
		m.H -= s.panelHeight(m.W, m.H)
		msg = m
	}
	inner, cmd := s.Screen.Update(msg)
	s.Screen = inner
	return s, cmd
}

// Spinning: the panel's spinner turns while a job runs, whatever the tab.
func (s *withJob) Spinning() bool {
	if sp, ok := s.Screen.(tui.Spinning); ok && sp.Spinning() {
		return true
	}
	return s.c.Run.Busy()
}

func (s *withJob) View(w, h int) string {
	panel := s.panel(w, h)
	if len(panel) == 0 {
		return s.Screen.View(w, h)
	}
	rest := h - len(panel)
	if rest < 3 {
		return strings.Join(ui.Pad(ui.Clip(panel, w), h), "\n")
	}
	return strings.Join(panel, "\n") + "\n" + s.Screen.View(w, rest)
}

func (s *withJob) panelHeight(w, h int) int { return len(s.panel(w, h)) }

// panel is the job box: what is running and on what, a bar with percent
// and time, and the last few things it logged. Nothing when idle.
func (s *withJob) panel(w, h int) []string {
	c, st := s.c, s.st
	if !c.St.Busy() || w < 20 || h < 8 {
		return nil
	}
	inner := w - 4
	spin := ""
	if f, ok := s.Screen.(interface{ spinFrame() string }); ok {
		spin = f.spinFrame() + " "
	}
	title := st.Warn.Render(spin + jobWords(c.St.Job.Kind))
	if c.jobItem != "" {
		title += st.Dim.Render("  ·  ") + ui.Clean(c.jobItem, 0)
	}
	elapsed := c.now().Sub(c.jobStart).Round(time.Second)
	var bar string
	if c.jobFrac >= 0 {
		right := fmt.Sprintf(" %3d%%  %s", int(c.jobFrac*100+0.5), clock(elapsed))
		bar = st.Progress(c.jobFrac, max(inner-ui.Width(right), 1), st.Theme.Accent, st.Theme.Muted) + st.Dim.Render(right)
	} else {
		bar = st.Dim.Render("working…  " + clock(elapsed))
	}
	lines := []string{ui.Truncate(title, inner), bar}
	// the last few log lines: what it has actually done
	tail := 3
	if h < 18 {
		tail = 1
	}
	log := c.St.Log
	if n := len(log); n > tail {
		log = log[n-tail:]
	}
	for _, l := range log {
		lines = append(lines, st.Dim.Render(ui.Truncate(ui.Clean(l, 0), inner)))
	}
	if c.St.CanCancel() {
		lines = append(lines, st.Dim.Render("x stops it"))
	}
	return st.Box("Working", lines, inner, st.Theme.Yellow, true)
}

func clock(d time.Duration) string {
	m := int(d.Minutes())
	return fmt.Sprintf("%d:%02d", m, int(d.Seconds())-m*60)
}

// spinFrame hands each tab's spinner frame to the panel.
func (t *libraryTab) spinFrame() string { return t.spin }
func (t *fixTab) spinFrame() string     { return t.spin }
func (t *summaryTab) spinFrame() string { return t.spin }
