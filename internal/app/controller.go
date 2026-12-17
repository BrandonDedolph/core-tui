// Package app is core-tui's half of core-lib/session: the controller that
// runs session's jobs and folds what they say into session.State, and the
// three tabs that draw that state. Everything a button does — the order of
// a sync, the write gate, what follows a refresh — is session's; this
// package only decides how it looks in a terminal and which key starts it.
package app

import (
	"context"
	"os/exec"
	"strings"
	"time"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/BrandonDedolph/core-lib/disk"
	"github.com/BrandonDedolph/core-lib/session"
	"github.com/BrandonDedolph/core-tui/internal/tui"
	"github.com/BrandonDedolph/core-tui/internal/ui"
)

// Controller owns the model and the machinery around it. It lives on the
// Bubble Tea goroutine: State is read by the tabs' View and changed only
// in Handle, never from a job.
type Controller struct {
	St      *session.State
	Cfg     session.Config
	CfgPath string
	Be      session.Backend
	Run     *session.Runner
	W       *session.Workflows

	seq     session.Sequencer
	det     session.Detector
	pending []session.Next // follow-ups waiting for the Runner to be free
	asks    chan askReq
	sudos   chan sudoReq
	// sudoCmd builds the process a write runs as root; tests swap it.
	sudoCmd func(exe string, args []string) *exec.Cmd
	now     func() time.Time
	// The running job as the progress panel shows it: when it started, the
	// last fraction it reported (kept across the phase messages between
	// albums, which carry none), and the item it is on.
	jobStart time.Time
	jobFrac  float64
	jobItem  string
	// lastAddDir is where the next Add to iPod folder pick starts.
	lastAddDir string
	// detectEvery is the poll's interval; 0 turns the poll off (tests).
	detectEvery time.Duration
}

// askReq is one question from a job goroutine, waiting for its answer.
type askReq struct {
	q     *session.Question
	reply chan string
}

// The controller's messages.
type (
	eventMsg      session.Event
	askMsg        askReq
	detectTickMsg struct{}
	detectMsg     struct {
		key    string
		news   session.DetectNews
		manual bool // from r, not the poll: the poll's tick is already armed
	}
	// changedMsg tells the tabs the model changed; they keep no copy of
	// it, so this only re-sizes lists and moves cursors into range.
	changedMsg struct{}
)

// NewController builds the controller over a backend and a config.
func NewController(be session.Backend, cfg session.Config, cfgPath string) *Controller {
	c := &Controller{
		St:          &session.State{},
		Cfg:         cfg,
		CfgPath:     cfgPath,
		Be:          be,
		Run:         session.NewRunner(),
		asks:        make(chan askReq),
		sudos:       make(chan sudoReq),
		sudoCmd:     sudoCommand,
		now:         time.Now,
		detectEvery: session.DetectInterval,
	}
	c.W = &session.Workflows{Backend: be, Ask: session.AskFunc(c.ask)}
	st := c.St
	st.Source = cfg.Source
	st.FixNames, st.Organize, st.FixLowRes = session.On(cfg.FixNames), session.On(cfg.FixOrganize), session.On(cfg.FixLowRes)
	st.DiscFolders = cfg.DiscFolders
	st.CLIPath, _ = session.CLIPath()
	st.Detecting = true
	return c
}

// ask is the Asker: it hands the question to the UI goroutine and blocks
// the job until the person answers, or the job is cancelled.
func (c *Controller) ask(ctx context.Context, q *session.Question) (string, error) {
	r := askReq{q: q, reply: make(chan string, 1)}
	select {
	case c.asks <- r:
	case <-ctx.Done():
		return "", ctx.Err()
	}
	select {
	case a := <-r.reply:
		return a, nil
	case <-ctx.Done():
		return "", ctx.Err()
	}
}

// Init starts listening and the first look for an iPod.
func (c *Controller) Init() tea.Cmd {
	return tea.Batch(c.waitEvent(), c.waitAsk(), c.waitSudo(), c.detectNow())
}

func (c *Controller) waitEvent() tea.Cmd {
	ch := c.Run.Events()
	return func() tea.Msg { return eventMsg(<-ch) }
}

func (c *Controller) waitAsk() tea.Cmd {
	return func() tea.Msg { return askMsg(<-c.asks) }
}

func (c *Controller) detectTick() tea.Cmd {
	if c.detectEvery == 0 {
		return nil
	}
	return tea.Tick(c.detectEvery, func(time.Time) tea.Msg { return detectTickMsg{} })
}

// detectNow polls once, off the UI goroutine. Not while a job runs: the
// job may be the one with the device open, and it ends with a refresh.
// The poll's result re-arms the next tick: there is one tick chain.
func (c *Controller) detectNow() tea.Cmd {
	if !c.idle() {
		return c.detectTick()
	}
	return c.look(false)
}

// lookNow is r with no iPod: one look now, outside the tick chain.
func (c *Controller) lookNow() tea.Cmd {
	if !c.idle() {
		return nil
	}
	return c.look(true)
}

func (c *Controller) look(manual bool) tea.Cmd {
	be := c.Be
	return func() tea.Msg {
		pods, err := be.Detect(context.Background())
		n := session.DetectNews{Found: len(pods) > 0}
		if !n.Found && err != nil {
			n.Err = session.FirstLine(err.Error())
		}
		return detectMsg{key: session.DetectKey(pods, err), news: n, manual: manual}
	}
}

// Handle takes the controller's own messages. ok is false for anything
// else, which the shell routes as usual.
func (c *Controller) Handle(msg tea.Msg, st *ui.Styles) (cmd tea.Cmd, ok bool) {
	switch msg := msg.(type) {
	case eventMsg:
		e := session.Event(msg)
		if e.Kind == session.EventProgress {
			if e.Pct >= 0 {
				c.jobFrac = float64(e.Pct)
			}
			if e.Text != "" {
				c.jobItem = e.Text
			}
		}
		next := c.seq.Event(c.St, &c.Cfg, e, c.now())
		c.pending = append(c.pending, next...)
		cmds := []tea.Cmd{c.waitEvent(), c.noteFor(e), c.status(st), changed}
		if e.Kind == session.EventDone && e.Job == session.JobAppUpdate && c.St.Relaunch != "" {
			// main starts the new program once the terminal is ours again
			return tea.Quit, true
		}
		if e.Kind == session.EventDone || e.Kind == session.EventError {
			cmds = append(cmds, c.runPending())
		}
		return tea.Batch(cmds...), true
	case sudoMsg:
		return tea.Batch(c.waitSudo(), c.runSudo(sudoReq(msg))), true
	case sudoDoneMsg:
		c.sudoDone(msg)
		return nil, true
	case askMsg:
		return tea.Batch(c.waitAsk(), tui.Push(questionScreen(st, askReq(msg)))), true
	case detectTickMsg:
		return c.detectNow(), true
	case detectMsg:
		var cmds []tea.Cmd
		if !msg.manual {
			cmds = append(cmds, c.detectTick())
		}
		if !c.idle() {
			// a job started after the look was taken: its result is stale,
			// and the job ends with a refresh of its own
			return tea.Batch(cmds...), true
		}
		if c.det.Change(msg.key) {
			c.St.Detecting = false
			refresh := c.St.ApplyDetect(msg.news)
			if d := &c.St.Device; !d.Found {
				// Refresh says this when it fails; a poll that never got
				// as far as a refresh must say it too.
				d.Elevated = disk.IsElevated()
				d.ElevationAdviceNeeded = !d.Elevated && strings.Contains(strings.ToLower(d.Err), "denied")
			}
			if refresh {
				cmds = append(cmds, c.Start(c.W.Refresh()))
			} else if msg.news.Found {
				c.det.Forget() // a job started between the poll and now: ask again
			}
			cmds = append(cmds, c.status(st), changed)
		}
		return tea.Batch(cmds...), true
	}
	return nil, false
}

func changed() tea.Msg { return changedMsg{} }

// Start runs a task, or queues nothing and logs why it cannot run.
func (c *Controller) Start(t session.Task) tea.Cmd {
	if t.Run == nil {
		if t.Reason != "" {
			c.St.Logf("%s", t.Reason)
			return tea.Batch(tui.Notify("job", ui.NoteInfo, t.Reason), changed)
		}
		return nil
	}
	if c.St.Busy() {
		return tui.Notify("job", ui.NoteWarn, "Busy — "+jobWords(c.St.Job.Kind)+" is still running")
	}
	if err := c.Run.Start(t.Kind, t.Run); err != nil {
		c.St.Logf("%s: %v", t.Kind, err)
		return tui.Notify("job", ui.NoteWarn, "Busy — "+c.St.Job.Kind.String()+" is still running")
	}
	c.St.Job = &session.JobStatus{Kind: t.Kind, Pct: -1}
	c.jobStart, c.jobFrac, c.jobItem = c.now(), -1, ""
	c.St.Notice = ""
	c.St.Logf("--- %s ---", t.Kind)
	return tea.Batch(tui.Notify("job", ui.NoteBusy, jobWords(t.Kind)+"…"), changed)
}

// runPending starts the next follow-up once the Runner is free, built
// from the model as it is now (a refresh may have changed the volume).
func (c *Controller) runPending() tea.Cmd {
	for len(c.pending) > 0 && !c.Run.Busy() {
		n := c.pending[0]
		c.pending = c.pending[1:]
		if n == session.NextSaveConfig {
			c.saveConfig()
			continue
		}
		t := c.taskFor(n)
		if t.Run == nil {
			continue
		}
		return c.Start(t)
	}
	return nil
}

func (c *Controller) taskFor(n session.Next) session.Task {
	switch n {
	case session.NextRefresh:
		return c.W.Refresh()
	case session.NextInspect:
		return c.W.Inspect(c.St.Source, c.St.DiscFolders)
	case session.NextDryRun:
		if c.St.Source == "" || c.St.Device.Volume == "" {
			return session.None("")
		}
		return c.W.DryRun(c.SyncInput())
	case session.NextEject:
		return c.W.Eject(c.St.Device.Volume)
	case session.NextLaunchCheck:
		return c.W.Check(true)
	}
	return session.None("")
}

// SyncInput snapshots the model for a sync.
func (c *Controller) SyncInput() session.SyncInput { return c.St.SyncInputFrom(c.Cfg) }

// SetSource is the one place the music folder changes: it is saved, the
// old folder's findings are dropped, and the folder is scanned and planned.
func (c *Controller) SetSource(path string) tea.Cmd {
	if path == "" {
		return nil
	}
	if !c.idle() {
		// A job may be scanning the old folder; switching under it would
		// file its findings under the new folder's name.
		return tui.Notify("job", ui.NoteWarn, "Busy — choose the folder again when "+jobWords(c.St.Job.Kind)+" has finished")
	}
	if path != c.St.Source {
		c.St.Report, c.St.ArtCands, c.St.ArtChoices = nil, nil, nil
		c.St.Journal, c.St.Albums = "", nil
		c.St.LibraryChanged = false
	}
	c.St.Source = path
	c.Cfg.Source = path
	c.saveConfig()
	c.pending = append(c.pending, session.NextDryRun)
	return c.Start(c.W.Inspect(path, c.St.DiscFolders))
}

func (c *Controller) saveConfig() {
	if c.CfgPath == "" {
		return
	}
	if err := session.SaveConfig(c.CfgPath, c.Cfg); err != nil {
		c.St.Logf("settings: could not save %s: %v", c.CfgPath, err)
	}
}

// noteFor turns an event into the bar's note: the running job's progress
// as a busy note, its end as ok or an error.
func (c *Controller) noteFor(e session.Event) tea.Cmd {
	switch e.Kind {
	case session.EventProgress:
		if e.Text != "" {
			return tui.Notify("job", ui.NoteBusy, ui.Clean(e.Text, 200))
		}
	case session.EventDone:
		if words := doneWords(e.Job, c.St); words != "" {
			return tui.Notify("job", ui.NoteOK, words)
		}
		return func() tea.Msg { return tui.ClearNoteMsg{Key: "job"} }
	case session.EventError:
		return tui.Notify("job", ui.NoteErr, e.Job.String()+" failed — "+ui.Clean(session.FirstLine(e.Text), 200)+" (l: the whole story)")
	}
	return nil
}

// jobWords is a job as the busy note names it.
func jobWords(k session.JobKind) string {
	switch k {
	case session.JobRefresh:
		return "Reading the iPod"
	case session.JobDryRun:
		return "Working out what to copy"
	case session.JobSync, session.JobSyncPrune:
		return "Syncing"
	case session.JobCheck:
		return "Checking for updates"
	case session.JobUpdate:
		return "Updating the firmware"
	case session.JobFlash:
		return "Writing the firmware"
	case session.JobInstall:
		return "Installing Core"
	case session.JobBackup:
		return "Backing up the firmware"
	case session.JobEject:
		return "Ejecting"
	case session.JobRename:
		return "Renaming"
	case session.JobInspect:
		return "Reading the music folder"
	case session.JobArt:
		return "Looking for covers"
	case session.JobFix:
		return "Fixing the music folder"
	case session.JobUndoFix:
		return "Undoing the last fix"
	case session.JobAppUpdate:
		return "Updating core-tui"
	}
	return k.String()
}

// doneWords is the ok note a finished job leaves, or "" for the quiet ones
// (a refresh, a scan, a plan: what they found is on screen).
func doneWords(k session.JobKind, st *session.State) string {
	switch k {
	case session.JobEject:
		return "Ejected — safe to unplug"
	case session.JobSync, session.JobSyncPrune:
		return "Sync finished"
	case session.JobUpdate, session.JobFlash, session.JobInstall:
		if st.Device.Firmware != "" {
			return "Firmware written — the iPod has " + st.Device.Firmware
		}
		return "Firmware written"
	case session.JobBackup:
		return st.Notice
	case session.JobRename:
		return "Renamed"
	case session.JobFix:
		return "Fixed — Undo is on the Fix tab"
	case session.JobUndoFix:
		return "Undone"
	case session.JobCheck:
		if st.UpdateAvailable() {
			return "Core " + st.Release.Tag + " is out — U updates"
		}
	}
	return ""
}

// status is the header's right side, from the model.
func (c *Controller) status(st *ui.Styles) tea.Cmd {
	s := c.St
	var segs []ui.Segment
	switch {
	case s.Busy():
		segs = append(segs, ui.Segment{Text: st.Warn.Render("◌ " + jobWords(s.Job.Kind)), Keep: true})
	case s.Device.Found && s.Ejected:
		segs = append(segs, ui.Segment{Text: st.Dim.Render("⏏ ejected"), Keep: true})
	case s.Device.Found:
		segs = append(segs, ui.Segment{Text: st.OK.Render("● " + deviceName(s)), Keep: true})
	default:
		segs = append(segs, ui.Segment{Text: st.Warn.Render("◌ looking for iPod"), Keep: true})
	}
	if s.Device.Found && s.Device.Firmware != "" {
		segs = append(segs, ui.Segment{Text: st.Dim.Render(ui.Clean(s.Device.Firmware, 40))})
	}
	if s.UpdateAvailable() {
		segs = append(segs, ui.Segment{Text: st.Key.Render("⬆ " + s.Release.Tag)})
	}
	if s.Device.Capacity > 0 {
		segs = append(segs, ui.Segment{Text: st.Dim.Render(ui.HumanBytes(s.Device.Free) + " free")})
	}
	return func() tea.Msg { return tui.StatusMsg{Segments: segs} }
}

// deviceName is the iPod as the header names it.
func deviceName(s *session.State) string {
	if n := ui.Clean(s.Device.Name, 40); n != "" {
		return n
	}
	return session.ModelWords(s.Device.Model)
}
