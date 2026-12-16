package app

import (
	"strings"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/BrandonDedolph/core-lib/session"
	"github.com/BrandonDedolph/core-tui/internal/tui"
	"github.com/BrandonDedolph/core-tui/internal/ui"
)

// The answer gestures, in a terminal. The window holds a button for two
// seconds before a firmware write; here the deliberate gesture is typing
// "write". Deleting from the iPod takes a capital key, as every destructive
// key in core-tui does. Everything else is enter or esc.
const (
	writeWord = "write"
	dangerKey = "Y"
)

// questionScreen is a session.Question as a modal confirm box. Every way
// out answers the job — the box calls back on esc too — so a job never
// waits on a question nobody can see.
func questionScreen(st *ui.Styles, r askReq) tui.Screen {
	q := r.q
	c := &ui.Confirm{Title: ui.Clean(q.Title, 200)}
	for _, p := range strings.Split(q.Body, "\n") {
		c.Body = append(c.Body, ui.Clean(p, 0))
	}
	for _, row := range q.Card {
		c.Rows = append(c.Rows, rowOf(row))
	}
	for _, row := range q.Items {
		c.Rows = append(c.Rows, rowOf(row))
	}
	if q.Total != "" {
		c.Rows = append(c.Rows, ui.Row{Label: "total", Value: ui.Clean(q.Total, 200)})
	}
	if q.Note != "" {
		c.Body = append(c.Body, "", ui.Clean(q.Note, 0))
	}
	ok := ui.Clean(q.OK, 60)
	yesKey := "enter"
	switch {
	case q.Only || q.Kind == session.AskInfo:
		if ok == "" {
			ok = "close"
		}
		c.Choices = []ui.Choice{{Key: "enter", Label: strings.ToLower(ok)}}
		yesKey = ""
	case q.Kind == session.AskWrite:
		c.Word = writeWord
		c.Body = append(c.Body, "", "Type "+writeWord+" and press enter to write. esc cancels; nothing is written.")
		c.Choices = []ui.Choice{{Key: "enter", Label: "write firmware", Danger: true}, {Key: ui.CancelKey, Label: "cancel"}}
	case q.Danger:
		yesKey = dangerKey
		c.Choices = []ui.Choice{{Key: dangerKey, Label: strings.ToLower(ok), Danger: true}, {Key: ui.CancelKey, Label: "cancel"}}
	default:
		if ok == "" {
			ok = "ok"
		}
		c.Choices = []ui.Choice{{Key: "enter", Label: strings.ToLower(ok)}, {Key: ui.CancelKey, Label: "cancel"}}
	}
	return tui.NewConfirm(st, c, func(key string) tea.Cmd {
		answer := ""
		if yesKey != "" && key == yesKey {
			answer = q.YesAnswer()
		}
		r.reply <- answer // buffered: never blocks the UI
		if answer == "" && key == ui.CancelKey {
			return tui.Notify("confirm", ui.NoteInfo, "Cancelled")
		}
		return func() tea.Msg { return nil }
	})
}

func rowOf(r session.CardRow) ui.Row {
	v := ui.Clean(r.Value, 200)
	if r.Mid != "" {
		v = ui.Clean(r.Mid, 200) + " · " + v
	}
	return ui.Row{Label: ui.Clean(r.Label, 120), Value: strings.TrimSuffix(v, " · ")}
}
