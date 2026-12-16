// Command core-tui is the terminal front end for Core, the iPod Video
// firmware: the same Library, Fix and Summary as core-app's window, in a
// terminal. What each key does lives in core-lib/session, shared with
// core-app; this binary draws it.
package main

import (
	"errors"
	"flag"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/BrandonDedolph/core-lib/selfupdate"
	"github.com/BrandonDedolph/core-lib/session"
	"github.com/BrandonDedolph/core-lib/version"
	"github.com/BrandonDedolph/core-tui/internal/app"
	"github.com/BrandonDedolph/core-tui/internal/tui"
	"github.com/BrandonDedolph/core-tui/internal/ui"
)

func init() {
	version.Product = "core-tui"
	version.Repo = "BrandonDedolph/core-tui"
}

func main() {
	ascii := flag.Bool("ascii", os.Getenv("CORE_TUI_ASCII") != "", "plain-ASCII spinner, for terminals without a Nerd Font (or set CORE_TUI_ASCII=1)")
	showVersion := flag.Bool("version", false, "print the version and exit")
	flag.Parse()
	if *showVersion {
		fmt.Println("core-tui", version.Version)
		return
	}

	// What a Windows update left behind (core-tui.old.exe and core.old.exe
	// can't be deleted while they run): gone now that they aren't.
	if exe, err := selfupdate.Executable(); err == nil {
		selfupdate.CleanOld(filepath.Dir(exe))
	}

	cfgPath, err := session.ConfigPath()
	if err != nil {
		fmt.Fprintln(os.Stderr, "core-tui:", err)
		os.Exit(1)
	}
	cfg, err := session.LoadConfig(cfgPath)
	if err != nil {
		fmt.Fprintln(os.Stderr, "core-tui: reading", cfgPath+":", err)
	}
	be := session.NewRealBackend(cfg.BackupDir)
	c := app.NewController(be, cfg, cfgPath)
	if runtime.GOOS != "windows" {
		be.Sudo = c.Sudo // writes run `sudo core …` in this terminal
	}
	c.St.Logf("core-tui %s", version.Version)
	if c.St.CLIPath != "" {
		c.St.Logf("core CLI: %s", c.St.CLIPath)
	} else {
		c.St.Logf("core CLI: not found beside core-tui — firmware writes will print the command instead")
	}

	m := tui.New(tui.Options{
		Theme:      ui.LoadTheme(ui.ThemePath()),
		ASCII:      *ascii,
		JobRunning: c.Run.Busy,
		Tabs:       c.Tabs,
		Hook:       c.Handle,
		Init:       c.Init(),
	})
	if _, err := tea.NewProgram(m, tea.WithAltScreen()).Run(); err != nil {
		fmt.Fprintln(os.Stderr, "core-tui:", err)
		os.Exit(1)
	}
	if exe := c.St.Relaunch; exe != "" {
		os.Exit(relaunch(exe, os.Args[1:]))
	}
}

// relaunch runs the updated program in this terminal and passes on its
// exit code. Not exec-and-exit: the shell would take the terminal back
// while the new core-tui is still drawing in it.
func relaunch(exe string, args []string) int {
	cmd := exec.Command(exe, args...)
	cmd.Stdin, cmd.Stdout, cmd.Stderr = os.Stdin, os.Stdout, os.Stderr
	if err := cmd.Run(); err != nil {
		var ee *exec.ExitError
		if errors.As(err, &ee) {
			return ee.ExitCode()
		}
		fmt.Fprintln(os.Stderr, "core-tui: updated, but starting", exe, "failed:", err)
		return 1
	}
	return 0
}
