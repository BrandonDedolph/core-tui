package app

import (
	"reflect"

	tea "github.com/charmbracelet/bubbletea"
)

// sequenceCmds unpacks tea.Sequence's unexported message type.
func sequenceCmds(msg tea.Msg) []tea.Cmd {
	v := reflect.ValueOf(msg)
	out := make([]tea.Cmd, v.Len())
	for i := range out {
		c, _ := v.Index(i).Interface().(tea.Cmd)
		out[i] = c
	}
	return out
}
