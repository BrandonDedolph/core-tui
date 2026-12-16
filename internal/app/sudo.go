package app

import (
	"errors"
	"os/exec"

	tea "github.com/charmbracelet/bubbletea"
)

// A firmware write off Windows needs root, and core-tui owns a terminal,
// so it does what the person would: it steps aside and runs the core CLI
// under sudo right there. sudo asks for the password, the CLI writes and
// narrates, and core-tui comes back when Enter is pressed. The typed
// confirmation has already been answered in core-tui; the child is told
// --yes and --no-relaunch by the flasher.

// sudoScript runs sudo and holds the result on screen: without the pause
// the alt screen would come back over the write's output before anyone
// read it. $0 is the name in messages; "$@" is the CLI and its arguments.
const sudoScript = `printf '\ncore-tui needs root to write the iPod. sudo may ask for your password.\n\n'
sudo -- "$@"
s=$?
if [ $s -eq 0 ]; then printf '\nDone.'; else printf '\nThe write did not finish (exit %s).' "$s"; fi
printf ' Press Enter to go back to core-tui.'
read -r _
exit $s`

type sudoReq struct {
	exe   string
	args  []string
	reply chan sudoResult
}

type sudoResult struct {
	code int
	err  error
}

type (
	sudoMsg     sudoReq
	sudoDoneMsg struct {
		req sudoReq
		err error
	}
)

// Sudo is session.RealBackend's Sudo: called on a job's goroutine, it
// hands the terminal over through the UI goroutine and waits.
func (c *Controller) Sudo(exe string, args []string) (int, string, error) {
	r := sudoReq{exe: exe, args: args, reply: make(chan sudoResult, 1)}
	c.sudos <- r
	res := <-r.reply
	return res.code, "", res.err
}

func (c *Controller) waitSudo() tea.Cmd {
	return func() tea.Msg { return sudoMsg(<-c.sudos) }
}

// sudoCommand is the process the terminal is handed to.
func sudoCommand(exe string, args []string) *exec.Cmd {
	return exec.Command("sh", append([]string{"-c", sudoScript, "core-tui", exe}, args...)...)
}

// runSudo suspends the program for the command; its exit code goes back
// to the waiting job.
func (c *Controller) runSudo(r sudoReq) tea.Cmd {
	return tea.ExecProcess(c.sudoCmd(r.exe, r.args), func(err error) tea.Msg { return sudoDoneMsg{r, err} })
}

func (c *Controller) sudoDone(m sudoDoneMsg) {
	res := sudoResult{}
	if m.err != nil {
		var ee *exec.ExitError
		if errors.As(m.err, &ee) {
			res.code = ee.ExitCode()
		} else {
			res.err = m.err // sh itself could not start
		}
	}
	m.req.reply <- res
}
