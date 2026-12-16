// Command core-tui is the terminal front end for Core, the iPod Video
// firmware: the same Library, Fix and Summary as core-app's window, in a
// terminal.
package main

import (
	"flag"
	"fmt"
	"os"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/BrandonDedolph/core-tui/internal/tui"
	"github.com/BrandonDedolph/core-tui/internal/ui"
)

func main() {
	ascii := flag.Bool("ascii", os.Getenv("CORE_TUI_ASCII") != "", "plain-ASCII spinner, for terminals without a Nerd Font (or set CORE_TUI_ASCII=1)")
	flag.Parse()

	m := tui.New(tui.Options{Theme: ui.LoadTheme(ui.ThemePath()), ASCII: *ascii})
	if _, err := tea.NewProgram(m, tea.WithAltScreen()).Run(); err != nil {
		fmt.Fprintln(os.Stderr, "core-tui:", err)
		os.Exit(1)
	}
}
