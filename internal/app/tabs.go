package app

import (
	"fmt"
	"strings"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/BrandonDedolph/core-lib/fwpart"
	"github.com/BrandonDedolph/core-lib/session"
	"github.com/BrandonDedolph/core-tui/internal/tui"
	"github.com/BrandonDedolph/core-tui/internal/ui"
)

// Tabs builds the three tabs over c, for tui.Options.Tabs.
func (c *Controller) Tabs(st *ui.Styles) [3]tui.Screen {
	return [3]tui.Screen{&libraryTab{c: c, st: st}, &fixTab{c: c, st: st}, &summaryTab{c: c, st: st}}
}

// shared are the keys every tab has: the log, and looking again.
func (c *Controller) shared(st *ui.Styles) []ui.Binding {
	return []ui.Binding{
		{Keys: []string{"l"}, Label: "log", Help: "everything Core has done, as it happens", Group: "App",
			Run: func() tea.Cmd { return tui.Push(newLogScreen(c, st)) }},
		{Keys: []string{"x"}, Label: "stop", Help: "stop the running job (firmware writes can't be stopped partway)", Group: "App",
			Enabled: c.St.CanCancel, Run: func() tea.Cmd {
				c.Run.Cancel()
				return tui.Notify("job", ui.NoteBusy, "Stopping…")
			}},
		{Keys: []string{"r"}, Label: "refresh", Help: "read the iPod again (or look for one now)", Group: "App",
			Enabled: c.idle, Run: func() tea.Cmd {
				if !c.St.Device.Found {
					c.det.Forget()
					return c.lookNow()
				}
				return c.Start(c.W.Refresh())
			}},
	}
}

// idle: nothing running, by the Runner AND by the model. The Runner goes
// idle a moment before its Done event is handled; a job started in that
// gap would have its status overwritten by the old job's Done.
func (c *Controller) idle() bool    { return !c.Run.Busy() && !c.St.Busy() }
func (c *Controller) found() bool   { return c.St.Device.Found && !c.St.Ejected }
func (c *Controller) mounted() bool { return c.found() && c.St.Device.Volume != "" }

// Spinning: every tab spins while a job runs, so the header's verdict and
// the tab's own busy line move together.
func (c *Controller) spinning() bool { return c.Run.Busy() || !c.St.Device.Found }

// ---------------------------------------------------------------- Library

// libraryTab is the music folder against the iPod: each album, whether it
// is on the iPod, and the keys that sync it.
type libraryTab struct {
	c    *Controller
	st   *ui.Styles
	cur  cursor
	spin string
}

func (t *libraryTab) Title() string  { return "Library" }
func (t *libraryTab) Spinning() bool { return t.c.spinning() }

func (t *libraryTab) Update(msg tea.Msg) (tui.Screen, tea.Cmd) {
	switch msg := msg.(type) {
	case tui.SpinFrameMsg:
		t.spin = msg.Frame
	case tui.SizeMsg:
		t.cur.page = max(msg.H-4, 1)
		t.cur.clamp(len(t.c.St.Albums))
	case changedMsg:
		t.cur.clamp(len(t.c.St.Albums))
	case tea.KeyMsg:
		t.cur.move(msg.String(), len(t.c.St.Albums))
	}
	return t, nil
}

func (t *libraryTab) Keys() ui.Keymap {
	c, st := t.c, t.st
	canSync := func() bool { return c.idle() && c.mounted() && c.St.Source != "" }
	bs := []ui.Binding{
		{Keys: []string{"j", "down", "k", "up", "g", "G", "pgdown", "pgup"}, Cap: "j/k", Help: "move", Group: "Library"},
		{Keys: []string{"enter"}, Label: "tracks", Help: "the album's tracks", Group: "Library",
			Enabled: func() bool { return t.selected() != nil }, Run: func() tea.Cmd {
				return tui.Push(newTracksScreen(st, *t.selected()))
			}},
		{Keys: []string{"o"}, Label: "music folder", Help: "choose the library the iPod mirrors (sync makes the iPod match it)", Group: "Library", Enabled: c.idle,
			Run: func() tea.Cmd {
				return tui.Push(newPathScreen(st, "Music folder",
					"The library the iPod should mirror: one folder per album. Sync makes the iPod match it.",
					tildeHome(c.St.Source), c.SetSource))
			}},
		{Keys: []string{"a"}, Label: "add to iPod", Help: "put a few new album folders on the iPod beside what is there (no music folder needed)",
			Group: "Library", Enabled: func() bool { return c.idle() && c.mounted() },
			Run: func() tea.Cmd { return tui.Push(newAddScreen(c, st)) }},
		{Keys: []string{"s"}, Label: "sync", Help: "copy what the iPod is missing (shows the plan first)", Group: "Library",
			Enabled: canSync, Run: func() tea.Cmd { return c.Start(c.W.SyncPreview(c.SyncInput())) }},
		{Keys: []string{"X"}, Label: "sync+remove", Help: "sync, then remove from the iPod what is no longer in the folder (asks twice)",
			Group: "Library", Danger: true, Enabled: canSync, Run: func() tea.Cmd { return c.Start(c.W.SyncAndRemove(c.SyncInput())) }},
		{Keys: []string{"e"}, Label: "eject", Help: "eject the iPod so it is safe to unplug", Group: "Library",
			Enabled: func() bool { return c.idle() && c.mounted() }, Run: func() tea.Cmd { return c.Start(c.W.Eject(c.St.Device.Volume)) }},
	}
	return ui.NewKeymap(append(bs, c.shared(st)...)...)
}

func (t *libraryTab) selected() *session.Album {
	a := t.c.St.Albums
	if t.cur.sel < 0 || t.cur.sel >= len(a) {
		return nil
	}
	return &a[t.cur.sel]
}

func (t *libraryTab) View(w, h int) string {
	s, st := t.c.St, t.st
	if s.Source == "" {
		return emptyState(st, "Library", w, h,
			st.Bright.Render("Two ways to fill the iPod:"),
			st.Key.Render("o")+st.Dim.Render("  Keep your whole library on this computer? Choose that music folder, and ")+
				st.Key.Render("s")+st.Dim.Render(" syncs the iPod to match it."),
			st.Key.Render("a")+st.Dim.Render("  Just have some new albums? Add those folders to the iPod, beside what is there. Nothing is removed."),
			t.deviceLine())
	}
	if len(s.Albums) == 0 {
		msg := "Nothing in " + ui.Clean(s.Source, 0) + " yet."
		if s.Busy() {
			msg = t.spin + " Reading " + ui.Clean(s.Source, 0) + "…"
		}
		return emptyState(st, "Library", w, h, st.Dim.Render(msg), t.deviceLine())
	}
	inner := max(w-4, 1)
	var lines []string
	lines = append(lines, ui.Spread(st.Dim.Render(ui.Clean(s.Source, 0)), t.planLine(), inner))
	rows := max(h-4, 1)
	from, to := t.cur.window(len(s.Albums), rows-1)
	for i := from; i < to; i++ {
		lines = append(lines, t.albumRow(s.Albums[i], i == t.cur.sel, inner))
	}
	return strings.Join(st.Panel(fmt.Sprintf("Library · %d albums", len(s.Albums)), lines, w, h, true), "\n")
}

// planLine is what a sync would do, from the last dry run.
func (t *libraryTab) planLine() string {
	s, st := t.c.St, t.st
	switch {
	case !s.Device.Found:
		return st.Warn.Render(t.spin + " no iPod")
	case s.Ejected:
		return st.Dim.Render("ejected")
	case s.PendingAlbums() > 0:
		return st.Warn.Render(fmt.Sprintf("%d to copy · %s", s.PendingAlbums(), ui.HumanBytes(s.PendingBytes())))
	}
	return st.OK.Render("✓ all on the iPod")
}

// lastLook is why the last look found nothing, and what to do when the
// answer is permission — the same advice core-app's window gives.
func lastLook(st *ui.Styles, s *session.State) []string {
	d := s.Device
	var out []string
	if d.Err != "" && d.Err != "the iPod was unplugged" {
		out = append(out, st.Dim.Render("last look: "+ui.Clean(d.Err, 300)))
	}
	if d.ElevationAdviceNeeded {
		out = append(out, st.Key.Render("Reading a raw disk needs permission: ")+
			st.Dim.Render("quit and run core-tui as root (sudo core-tui), or give your user access to the disk."))
	}
	return out
}

func (t *libraryTab) deviceLine() string {
	s, st := t.c.St, t.st
	if s.Device.Found {
		return st.OK.Render("● " + deviceName(s) + " is connected")
	}
	return st.Dim.Render("Plug in your iPod in disk mode — hold ") + st.Key.Render("Select+Play") +
		st.Dim.Render(" while it restarts. ") + st.Warn.Render(t.spin+" Looking…")
}

func (t *libraryTab) albumRow(a session.Album, sel bool, w int) string {
	st := t.st
	var mark string
	switch a.State {
	case session.TileNew:
		mark = st.Warn.Render("+")
	case session.TileChanged:
		mark = st.Warn.Render("~")
	default:
		mark = st.OK.Render("✓")
	}
	right := st.Dim.Render(fmt.Sprintf("%3d tracks %9s", a.Tracks, ui.HumanBytes(a.Bytes)))
	name := ui.Clean(a.Title, 0)
	if name == "" {
		name = ui.Clean(session.FileBase(a.Dir), 0)
	}
	line := mark + " " + ui.FitName(name, max(w-2-ui.Width(right)-1, 1)) + " " + right
	if sel {
		return selRow(st, line, w)
	}
	return line
}

// -------------------------------------------------------------------- Fix

// fixTab is the music folder's problems by category, the toggles that say
// which Fix all repairs, and Fix all and Undo.
type fixTab struct {
	c    *Controller
	st   *ui.Styles
	cur  cursor
	spin string
}

func (t *fixTab) Title() string  { return "Fix" }
func (t *fixTab) Spinning() bool { return t.c.Run.Busy() }

func (t *fixTab) Update(msg tea.Msg) (tui.Screen, tea.Cmd) {
	switch msg := msg.(type) {
	case tui.SpinFrameMsg:
		t.spin = msg.Frame
	case tui.SizeMsg:
		t.cur.page = max(msg.H-6, 1)
		t.cur.clamp(len(session.Categories))
	case tea.KeyMsg:
		t.cur.move(msg.String(), len(session.Categories))
	}
	return t, nil
}

// toggle is the setting a category's tick box changes, or nil for the
// categories Fix all reports but does not change (duplicates, attention).
func (t *fixTab) toggle(cat session.Category) (*bool, func(v bool)) {
	s, cfg := t.c.St, &t.c.Cfg
	switch cat {
	case session.CatNames:
		return &s.FixNames, func(v bool) { cfg.FixNames = &v }
	case session.CatFolders:
		return &s.Organize, func(v bool) { cfg.FixOrganize = &v }
	case session.CatLowRes:
		return &s.FixLowRes, func(v bool) { cfg.FixLowRes = &v }
	case session.CatDiscs:
		return &s.DiscFolders, func(v bool) { cfg.DiscFolders = v }
	}
	return nil, nil
}

func (t *fixTab) Keys() ui.Keymap {
	c, st := t.c, t.st
	hasReport := func() bool { return c.St.Report != nil }
	bs := []ui.Binding{
		{Keys: []string{"j", "down", "k", "up"}, Cap: "j/k", Help: "move", Group: "Fix"},
		{Keys: []string{"space"}, Label: "toggle", Help: "include or leave out this kind of fix", Group: "Fix",
			Enabled: func() bool { p, _ := t.toggle(session.Categories[t.cur.sel]); return p != nil && c.idle() },
			Run: func() tea.Cmd {
				p, save := t.toggle(session.Categories[t.cur.sel])
				*p = !*p
				save(*p)
				c.saveConfig()
				if session.Categories[t.cur.sel] == session.CatDiscs { // changes the scan itself
					return c.Start(c.W.Inspect(c.St.Source, c.St.DiscFolders))
				}
				return nil
			}},
		{Keys: []string{"c"}, Label: "check", Help: "scan the music folder for missing art, bad names and files the iPod can't play",
			Group: "Fix", Enabled: func() bool { return c.idle() && c.St.Source != "" },
			Run: func() tea.Cmd { return c.Start(c.W.Inspect(c.St.Source, c.St.DiscFolders)) }},
		{Keys: []string{"a"}, Label: "find covers", Help: "look online for covers the albums are missing", Group: "Fix",
			Enabled: func() bool { return c.idle() && hasReport() }, Run: func() tea.Cmd { return c.Start(c.W.Candidates(c.St.Report)) }},
		{Keys: []string{"F"}, Label: "fix all", Help: "rename, organize and add covers as ticked (asks first)", Group: "Fix", Danger: true,
			Enabled: func() bool { return c.idle() && hasReport() }, Run: func() tea.Cmd { return c.Start(c.W.Fix(c.St)) }},
		{Keys: []string{"Z"}, Label: "undo", Help: "put back what the last Fix all changed", Group: "Fix", Danger: true,
			Enabled: func() bool { return c.idle() && c.St.Journal != "" }, Run: func() tea.Cmd {
				return tui.Push(tui.NewConfirm(st, &ui.Confirm{
					Title:   "Undo the last fix?",
					Body:    []string{"Puts names, folders and replaced covers back as they were before Fix all."},
					Choices: []ui.Choice{{Key: "Z", Label: "undo", Danger: true}, {Key: ui.CancelKey, Label: "cancel"}},
				}, func(key string) tea.Cmd {
					if key == "Z" {
						return c.Start(c.W.Undo(c.St.Journal))
					}
					return nil
				}))
			}},
	}
	return ui.NewKeymap(append(bs, c.shared(st)...)...)
}

func (t *fixTab) View(w, h int) string {
	s, st := t.c.St, t.st
	if s.Report == nil {
		if s.Busy() && s.Job.Kind == session.JobInspect {
			return emptyState(st, "Fix", w, h, st.Warn.Render(t.spin+" Checking the music folder…"))
		}
		if s.Source == "" {
			return emptyState(st, "Fix", w, h, st.Dim.Render("Choose a music folder first: ")+st.Key.Render("o")+st.Dim.Render(" on the Library tab."))
		}
		return emptyState(st, "Fix", w, h, st.Dim.Render("Nothing checked yet. Press ")+st.Key.Render("c")+
			st.Dim.Render(" to check the music folder for missing art, bad tags and files the iPod can't play."))
	}
	inner := max(w-4, 1)
	var lines []string
	for i, cat := range session.Categories {
		n := cat.Count(s.Report)
		box := "   "
		if p, _ := t.toggle(cat); p != nil {
			box = "[ ]"
			if *p {
				box = "[x]"
			}
		}
		count := st.OK.Render("  ✓")
		if n > 0 {
			count = st.Warn.Render(fmt.Sprintf("%3d", n))
		}
		line := box + " " + count + "  " + ui.FitName(cat.Title()+st.Dim.Render(" — "+cat.Sub()), max(inner-10, 1))
		if i == t.cur.sel {
			line = selRow(st, line, inner)
		}
		lines = append(lines, line)
	}
	lines = append(lines, "")
	for _, p := range strings.Split(s.FixSummary(), "\n") {
		lines = append(lines, ui.Wrap(st.Dim.Render(ui.Clean(p, 0)), inner)...)
	}
	if cost := s.CostLine(); cost != "" {
		lines = append(lines, ui.Wrap(st.Dim.Render(ui.Clean(cost, 0)), inner)...)
	}
	if s.Journal != "" {
		lines = append(lines, st.Dim.Render("Z undoes the last fix."))
	}
	return strings.Join(st.Panel("Fix · "+ui.Clean(s.Source, 0), lines, w, h, true), "\n")
}

// ---------------------------------------------------------------- Summary

// summaryTab is the iPod: what it is, its firmware, the library on it, its
// backups, and the firmware keys.
type summaryTab struct {
	c    *Controller
	st   *ui.Styles
	spin string
}

func (t *summaryTab) Title() string  { return "Summary" }
func (t *summaryTab) Spinning() bool { return t.c.spinning() }

func (t *summaryTab) Update(msg tea.Msg) (tui.Screen, tea.Cmd) {
	if f, ok := msg.(tui.SpinFrameMsg); ok {
		t.spin = f.Frame
	}
	return t, nil
}

func (t *summaryTab) Keys() ui.Keymap {
	c, st := t.c, t.st
	s := c.St
	ready := func() bool { return c.idle() && c.found() }
	hasCore := func() bool { return s.Device.Installed.Kind != fwpart.Other }
	bs := []ui.Binding{
		{Keys: []string{"u"}, Label: "check updates", Help: "ask GitHub for the latest Core", Group: "Firmware",
			Enabled: c.idle, Run: func() tea.Cmd { return c.Start(c.W.Check(false)) }},
		{Keys: []string{"U"}, Label: "update", Help: "write the latest Core (asks you to type \"write\")", Group: "Firmware", Danger: true,
			Enabled: func() bool { return ready() && hasCore() && s.UpdateAvailable() },
			Run:     func() tea.Cmd { return c.Start(c.W.Update(s.Gate("Update to "+s.Release.Tag), s.Release)) }},
		{Keys: []string{"I"}, Label: "install", Help: "put Core on an iPod running Apple's firmware (asks you to type \"write\")",
			Group: "Firmware", Danger: true, Enabled: func() bool { return ready() && !hasCore() },
			Run: func() tea.Cmd { return c.Start(c.W.Install(s.Gate("Install Core"), s.Release, s.InstallFile)) }},
		{Keys: []string{"W"}, Label: "write file", Help: "write a firmware image you have (asks you to type \"write\")",
			Group: "Firmware", Danger: true, Enabled: ready, Run: func() tea.Cmd {
				fs := newPathScreen(st, "Firmware file", "The image to write, e.g. ~/Downloads/core.bin. tab completes.", tildeHome(s.FlashFile), func(p string) tea.Cmd {
					s.FlashFile = p
					return c.Start(c.W.Flash(s.Gate("Write "+session.FileBase(p)), p))
				})
				fs.files = true
				return tui.Push(fs)
			}},
		{Keys: []string{"b"}, Label: "backup", Help: "save the iPod's firmware partition", Group: "Firmware",
			Enabled: ready, Run: func() tea.Cmd { return c.Start(c.W.Backup(s.Device.Serial)) }},
		{Keys: []string{"R"}, Label: "repair", Help: "rebuild the library on the iPod (asks first)", Group: "iPod", Danger: true,
			Enabled: func() bool { return ready() && len(s.Library.Findings) > 0 },
			Run:     func() tea.Cmd { return c.Start(c.W.Repair(c.SyncInput(), s.Library)) }},
		{Keys: []string{"n"}, Label: "rename", Help: "the iPod's name, as Core shows it", Group: "iPod",
			Enabled: func() bool { return ready() && c.mounted() }, Run: func() tea.Cmd {
				return tui.Push(newInputScreen(st, "Name this iPod", "Shown by Core and in this app.", s.Device.Name, func(name string) tea.Cmd {
					return c.Start(c.W.Rename(s.Device.Volume, s.Device.Serial, name))
				}))
			}},
		{Keys: []string{"e"}, Label: "eject", Help: "eject the iPod so it is safe to unplug", Group: "iPod",
			Enabled: func() bool { return c.idle() && c.mounted() }, Run: func() tea.Cmd { return c.Start(c.W.Eject(s.Device.Volume)) }},
		{Keys: []string{"A"}, Label: "update core-tui", Help: "replace core-tui and its core with the newer release, then restart (asks first)",
			Group: "App", Danger: true, Enabled: func() bool { return c.idle() && s.NewerApp != "" },
			Run: func() tea.Cmd { return c.Start(c.W.UpdateApp(s.NewerApp)) }},
	}
	return ui.NewKeymap(append(bs, c.shared(st)...)...)
}

func (t *summaryTab) View(w, h int) string {
	s, st := t.c.St, t.st
	if !s.Device.Found {
		return emptyState(st, "Summary", w, h, append([]string{
			st.Dim.Render("No iPod yet. Plug it in in disk mode — hold ") + st.Key.Render("Select+Play") + st.Dim.Render(" while it restarts."),
			st.Warn.Render(t.spin + " Looking…")}, lastLook(st, s)...)...)
	}
	inner := max(w-4, 1)
	d := s.Device
	row := func(label, value string) string {
		return st.Dim.Render(ui.FitCell(label, 14)) + ui.Truncate(value, max(inner-14, 1))
	}
	ipod := st.Bright.Render(deviceName(s))
	if model := session.ModelWords(d.Model); model != deviceName(s) {
		ipod += st.Dim.Render(" · " + model) // only when the name isn't already the model
	}
	lines := []string{row("iPod", ipod)}
	if d.Serial != "" {
		lines = append(lines, row("serial", ui.Clean(d.Serial, 40)))
	}
	lines = append(lines, row("disk", ui.Clean(d.Path, 80)+st.Dim.Render(" · "+ui.HumanBytes(d.Size))))
	if d.Volume != "" {
		lines = append(lines, row("music volume", ui.Clean(d.Volume, 80)+st.Dim.Render(fmt.Sprintf(" · %s free of %s", ui.HumanBytes(d.Free), ui.HumanBytes(d.Capacity)))))
	}
	lines = append(lines, "")
	fw := ui.Clean(d.Firmware, 60)
	if d.Installed.Kind == fwpart.Other {
		fw = st.Warn.Render("Apple's firmware — I installs Core")
	}
	lines = append(lines, row("firmware", fw))
	if d.Boot != "" {
		lines = append(lines, row("last boot", ui.Clean(d.Boot, 0)))
	}
	switch {
	case s.UpdateAvailable():
		lines = append(lines, row("latest", st.Key.Render(ui.Clean(s.Release.Tag, 40))+st.Dim.Render(" — U updates")))
	case s.FirmwareAhead():
		lines = append(lines, row("latest", ui.Clean(s.Release.Tag, 40)+st.Dim.Render(" — the iPod runs a newer build than this release")))
	case s.Release.Checked:
		lines = append(lines, row("latest", st.OK.Render(ui.Clean(s.Release.Tag, 40)+" ✓ up to date")))
	default:
		lines = append(lines, row("latest", st.Dim.Render("not checked — u asks GitHub")))
	}
	if !d.Tested {
		lines = append(lines, st.Bad.Render("! untested hardware: Core will not write firmware to this model"))
	}
	lines = append(lines, "")
	lib := s.Library
	switch {
	case !lib.Present:
		lines = append(lines, row("library", st.Dim.Render("none yet — a sync builds it")))
	default:
		lines = append(lines, row("library", fmt.Sprintf("%d songs · %d albums · %d genres", lib.Songs, lib.Albums, lib.Genres)))
	}
	for _, f := range lib.Findings {
		lines = append(lines, st.Warn.Render("  ! ")+ui.Truncate(ui.Clean(f.Text, 0), max(inner-4, 1)))
	}
	if len(lib.Findings) > 0 {
		lines = append(lines, st.Dim.Render("  R repairs the library."))
	}
	lines = append(lines, "")
	switch {
	case s.Backups.Count > 0:
		lines = append(lines, row("backups", fmt.Sprintf("%d in %s", s.Backups.Count, ui.Clean(s.Backups.Dir, 0))))
	default:
		lines = append(lines, row("backups", st.Dim.Render("none yet — b saves one")))
	}
	if s.NewerApp != "" {
		lines = append(lines, "", st.Key.Render("core-tui "+ui.Clean(s.NewerApp, 40)+" is out")+st.Dim.Render(" — A updates it"))
	}
	if s.Notice != "" {
		lines = append(append(lines, ""), ui.Wrap(st.Dim.Render(ui.Clean(s.Notice, 0)), inner)...)
	}
	if s.Busy() {
		lines = append(lines, "", t.jobLine(inner))
	}
	return strings.Join(st.Panel("Summary", lines, w, h, true), "\n")
}

// jobLine is the running job's progress bar, if it reports one.
func (t *summaryTab) jobLine(w int) string {
	j, st := t.c.St.Job, t.st
	text := st.Warn.Render(t.spin + " " + jobWords(j.Kind))
	if j.Pct < 0 {
		return text
	}
	return text + " " + st.Progress(float64(j.Pct), max(w-ui.Width(text)-1, 1), st.Theme.Accent, st.Theme.Muted)
}

// emptyState draws a tab's empty state: a panel of dim sentences, the key
// they teach in accent.
func emptyState(st *ui.Styles, title string, w, h int, paras ...string) string {
	inner := max(w-4, 1)
	var lines []string
	for i, p := range paras {
		if i > 0 {
			lines = append(lines, "")
		}
		lines = append(lines, ui.Wrap(p, inner)...)
	}
	if h < 3 || w < 12 {
		return strings.Join(ui.Pad(ui.Clip(lines, w), h), "\n")
	}
	return strings.Join(st.Panel(title, lines, w, h, true), "\n")
}
