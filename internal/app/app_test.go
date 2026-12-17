package app

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"sync"
	"testing"
	"time"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/BrandonDedolph/core-lib/disk"
	"github.com/BrandonDedolph/core-lib/doctor"
	"github.com/BrandonDedolph/core-lib/fwpart"
	"github.com/BrandonDedolph/core-lib/library"
	"github.com/BrandonDedolph/core-lib/session"
	"github.com/BrandonDedolph/core-lib/syncer"
	"github.com/BrandonDedolph/core-tui/internal/tui"
	"github.com/BrandonDedolph/core-tui/internal/ui"
)

// fakeBackend is an iPod with Core on it, and no network. Anything the
// test did not expect panics through the nil embedded interface — a
// test must never reach real hardware or GitHub.
type fakeBackend struct {
	session.Backend
	mu    sync.Mutex
	calls []string
	syncs []syncer.Options
}

// Sync records what it was asked and plans nothing: no files, no device.
func (f *fakeBackend) Sync(_ context.Context, o syncer.Options, _ func(session.Event)) (*syncer.Plan, error) {
	f.called("sync")
	f.mu.Lock()
	f.syncs = append(f.syncs, o)
	f.mu.Unlock()
	return &syncer.Plan{Scan: &library.Scan{}}, nil
}

func (f *fakeBackend) called(s string) {
	f.mu.Lock()
	f.calls = append(f.calls, s)
	f.mu.Unlock()
}

func (f *fakeBackend) Calls() string {
	f.mu.Lock()
	defer f.mu.Unlock()
	return strings.Join(f.calls, ",")
}

func (f *fakeBackend) Detect(context.Context) ([]disk.IPod, error) {
	f.called("detect")
	return []disk.IPod{{Disk: disk.Disk{Path: "/dev/sdz", Serial: "SER1"}}}, nil
}

func (f *fakeBackend) Refresh(context.Context) (session.Device, session.Library, error) {
	f.called("refresh")
	return session.Device{Found: true, Path: "/dev/sdz", Model: "MA446", Serial: "SER1", Volume: "/run/media/ipod",
			Size: 30 << 30, Free: 10 << 30, Capacity: 29 << 30, Tested: true, Firmware: "Core v0.9.0",
			Installed: fwpart.Installed{Kind: fwpart.Core, Version: "v0.9.0"}},
		session.Library{Present: true, Songs: 120, Albums: 10, Genres: 4}, nil
}

func (f *fakeBackend) Backups(context.Context, string) (time.Time, int, string) {
	f.called("backups")
	return time.Time{}, 2, "/backups"
}

func (f *fakeBackend) ReadDeviceLog(context.Context, string) ([]doctor.BootLog, error) {
	f.called("devicelog")
	return nil, nil
}

func (f *fakeBackend) Release(context.Context) (session.Release, error) {
	f.called("release")
	return session.Release{Checked: true, Tag: "v1.0.0"}, nil
}

func (f *fakeBackend) AppRelease(context.Context) (string, string, error) {
	f.called("apprelease")
	return "", "", errors.New("offline")
}

// count is how many times call appears in a comma-separated call list.
func count(calls, call string) int {
	n := 0
	for _, c := range strings.Split(calls, ",") {
		if c == call {
			n++
		}
	}
	return n
}

func newTestController() (*Controller, *fakeBackend) {
	be := &fakeBackend{}
	c := NewController(be, session.Config{}, "")
	c.detectEvery = 0
	c.St.CLIPath = "/usr/bin/core"
	return c, be
}

// pump feeds the Runner's events to Handle until the Runner is idle with
// nothing queued, the way the program's loop would. Commands that come
// back are dropped: they are notes and re-arms, which the test drives
// itself.
func pump(t *testing.T, c *Controller, st *ui.Styles) {
	t.Helper()
	deadline := time.After(5 * time.Second)
	for {
		select {
		case e := <-c.Run.Events():
			c.Handle(eventMsg(e), st)
		case <-time.After(50 * time.Millisecond):
			if !c.Run.Busy() && len(c.pending) == 0 {
				return
			}
		case <-deadline:
			t.Fatalf("jobs did not settle; calls so far: %v", c.Be.(*fakeBackend).Calls())
		}
	}
}

func TestDetectRefreshesThenChecksOnce(t *testing.T) {
	c, be := newTestController()
	st := ui.NewStyles(ui.ANSI)
	msg := c.detectNow()()
	c.Handle(msg, st)
	pump(t, c, st)

	if !c.St.Device.Found || c.St.Device.Serial != "SER1" {
		t.Fatalf("device not applied: %+v", c.St.Device)
	}
	if c.St.Backups.Count != 2 {
		t.Errorf("backups not applied: %+v", c.St.Backups)
	}
	if !c.St.Release.Checked || c.St.Release.Tag != "v1.0.0" {
		t.Errorf("the launch check did not run: %+v (calls %s)", c.St.Release, be.Calls())
	}
	if !c.St.UpdateAvailable() {
		t.Error("v1.0.0 over v0.9.0 should be an update")
	}

	// The same iPod on the next poll is not news: no second refresh.
	before := be.Calls()
	c.Handle(c.detectNow()(), st)
	pump(t, c, st)
	if got := count(be.Calls(), "refresh"); got != count(before, "refresh") {
		t.Errorf("a repeat poll refreshed again: %s", be.Calls())
	}
	if count(be.Calls(), "release") != 1 {
		t.Errorf("the launch check ran more than once: %s", be.Calls())
	}
}

func TestUnplugForgetsTheDevice(t *testing.T) {
	c, _ := newTestController()
	st := ui.NewStyles(ui.ANSI)
	c.Handle(c.detectNow()(), st)
	pump(t, c, st)
	c.Handle(detectMsg{key: "none", news: session.DetectNews{}}, st)
	if c.St.Device.Found {
		t.Fatal("an unplugged iPod is still shown")
	}
}

// answer drives a question screen with keys and returns what the job got.
func answer(t *testing.T, q *session.Question, keys ...tea.KeyMsg) string {
	t.Helper()
	r := askReq{q: q, reply: make(chan string, 1)}
	var s tui.Screen = questionScreen(ui.NewStyles(ui.ANSI), r)
	for _, k := range keys {
		var cmd tea.Cmd
		s, cmd = s.Update(k)
		_ = cmd
	}
	select {
	case a := <-r.reply:
		return a
	default:
		return "<none>"
	}
}

func runes(s string) tea.KeyMsg { return tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune(s)} }

var (
	enter = tea.KeyMsg{Type: tea.KeyEnter}
	esc   = tea.KeyMsg{Type: tea.KeyEsc}
)

func TestWriteQuestionNeedsTheWord(t *testing.T) {
	q := func() *session.Question {
		return &session.Question{Kind: session.AskWrite, Title: "Write firmware?", Want: "yes"}
	}
	if a := answer(t, q(), enter); a != "<none>" {
		t.Errorf("enter with nothing typed answered %q", a)
	}
	if a := answer(t, q(), runes("wri"), enter); a != "<none>" {
		t.Errorf("enter with half the word answered %q", a)
	}
	if a := answer(t, q(), runes("write"), enter); !q().Yes(a) {
		t.Errorf("typing write then enter answered %q, which is not yes", a)
	}
	if a := answer(t, q(), runes("wr"), esc); a != "" {
		t.Errorf("esc answered %q, want a refusal", a)
	}
}

func TestDangerQuestionTakesTheCapital(t *testing.T) {
	q := &session.Question{Title: "Remove 3 albums?", OK: "Remove", Danger: true}
	if a := answer(t, q, enter); a != "<none>" {
		t.Errorf("enter answered a danger question: %q", a)
	}
	if a := answer(t, q, runes("y")); a != "<none>" {
		t.Errorf("lowercase y answered a danger question: %q", a)
	}
	if a := answer(t, q, runes("Y")); !q.Yes(a) {
		t.Errorf("Y answered %q", a)
	}
	if a := answer(t, q, esc); q.Yes(a) {
		t.Error("esc said yes")
	}
}

func TestInfoQuestionIsNeverYes(t *testing.T) {
	q := &session.Question{Kind: session.AskInfo, Title: "Nothing to remove", Only: true}
	if a := answer(t, q, enter); q.Yes(a) {
		t.Errorf("an info box said yes: %q", a)
	}
}

func TestAskUnblocksOnCancel(t *testing.T) {
	c, _ := newTestController()
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() { _, err := c.ask(ctx, &session.Question{Title: "?"}); done <- err }()
	cancel()
	select {
	case err := <-done:
		if !errors.Is(err, context.Canceled) {
			t.Errorf("err = %v", err)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("a cancelled job stayed blocked on its question")
	}
}

// populated is a model with everything on screen: a device with an update
// and findings, a long folder, albums, a report-less Fix and a busy job.
func populated(t *testing.T) *Controller {
	c, _ := newTestController()
	st := ui.NewStyles(ui.ANSI)
	c.Handle(c.detectNow()(), st)
	pump(t, c, st)
	s := c.St
	s.Source = "/home/someone/Music/" + strings.Repeat("very long folder name ", 6)
	s.Device.Name = "Brandon's iPod with a long, long name\x1b[2J"
	s.Library.Findings = []doctor.Finding{{Text: "The library index is older than the music on the iPod; Repair rebuilds it."}}
	for i := 0; i < 40; i++ {
		s.Albums = append(s.Albums, session.Album{Title: fmt.Sprintf("Album %d — %s", i, strings.Repeat("x", i)),
			Tracks: i + 1, Bytes: int64(i) << 24, State: session.TileState(i % 3),
			TrackList: []session.Track{{Number: 1, Title: "Song", Length: 3 * time.Minute, Size: 1 << 22}}})
	}
	for i := 0; i < 50; i++ {
		s.Logf("log line %d %s", i, strings.Repeat("words ", i%9))
	}
	s.Notice = "Backed up to /backups/ipod-SER1.bin"
	return c
}

// TestLayoutSweep draws every tab and popup at many sizes with a full
// model, and checks nothing spills: no more lines than the height, none
// wider than the width, and no raw escape from a hostile name.
func TestLayoutSweep(t *testing.T) {
	c := populated(t)
	sizes := [][2]int{{30, 8}, {40, 12}, {60, 16}, {80, 24}, {100, 30}, {120, 40}, {200, 60}}
	popups := map[string]func(st *ui.Styles) tui.Screen{
		"none":   nil,
		"log":    func(st *ui.Styles) tui.Screen { return newLogScreen(c, st) },
		"tracks": func(st *ui.Styles) tui.Screen { return newTracksScreen(st, c.St.Albums[3]) },
		"input": func(st *ui.Styles) tui.Screen {
			return newInputScreen(st, "Music folder", "hint", c.St.Source, func(string) tea.Cmd { return nil })
		},
		"add": func(st *ui.Styles) tui.Screen {
			s := newAddScreen(c, st)
			for i := 0; i < 30; i++ {
				s.folders = append(s.folders, fmt.Sprintf("/home/someone/Downloads/%d %s", i, strings.Repeat("長い名前 ", i%7)))
			}
			return s
		},
		"path": func(st *ui.Styles) tui.Screen {
			s := newPathScreen(st, "Folder to add", "hint", c.St.Source, nil)
			for i := 0; i < 20; i++ {
				s.cands = append(s.cands, fmt.Sprintf("Candidate folder %d %s/", i, strings.Repeat("x", i)))
			}
			return s
		},
		"write": func(st *ui.Styles) tui.Screen {
			return questionScreen(st, askReq{q: &session.Question{Kind: session.AskWrite, Title: "Install Core?",
				Body: "Writes Core.\nSecond paragraph.", Card: []session.CardRow{{Label: "iPod", Value: "x"}}}, reply: make(chan string, 1)})
		},
	}
	for name, mk := range popups {
		for tab := 0; tab < 3; tab++ {
			for _, sz := range sizes {
				m := tui.New(tui.Options{Tabs: c.Tabs, Hook: c.Handle})
				m.Update(tea.WindowSizeMsg{Width: sz[0], Height: sz[1]})
				for i := 0; i < tab; i++ {
					m.Update(tea.KeyMsg{Type: tea.KeyTab})
				}
				if mk != nil {
					m.Update(tui.PushMsg{Screen: mk(m.Styles())})
				}
				out := m.View()
				lines := strings.Split(out, "\n")
				if len(lines) > sz[1] {
					t.Errorf("%s tab %d %dx%d: %d lines", name, tab, sz[0], sz[1], len(lines))
				}
				for i, l := range lines {
					if w := ui.Width(l); w > sz[0] {
						t.Errorf("%s tab %d %dx%d: line %d is %d wide", name, tab, sz[0], sz[1], i, w)
					}
				}
				if strings.Contains(out, "\x1b[2J") {
					t.Errorf("%s tab %d %dx%d: a hostile name reached the terminal", name, tab, sz[0], sz[1])
				}
			}
		}
	}
}

// TestKeymapsValidate: every tab's keymap, idle and busy, passes the
// foundation's rules (no duplicate keys, danger only on capitals).
func TestKeymapsValidate(t *testing.T) {
	c := populated(t)
	st := ui.NewStyles(ui.ANSI)
	for _, s := range c.Tabs(st) {
		if err := s.Keys().Validate(); err != nil {
			t.Errorf("%s: %v", s.Title(), err)
		}
	}
}

// The input box cuts a long value by cells: a path of wide characters
// used to index past its start and panic.
func TestInputBoxWideCharacters(t *testing.T) {
	st := ui.NewStyles(ui.ANSI)
	s := newInputScreen(st, "Music folder", "hint", "/音楽/"+strings.Repeat("日本語", 30), func(string) tea.Cmd { return nil })
	for _, w := range []int{20, 40, 80, 120} {
		for _, l := range strings.Split(s.View(w, 20), "\n") {
			if ui.Width(l) > w {
				t.Errorf("width %d: a %d-wide line", w, ui.Width(l))
			}
		}
	}
}

// r with no iPod looks once; it must not start a second poll loop.
func TestLookNowDoesNotRearmThePoll(t *testing.T) {
	c, _ := newTestController()
	c.detectEvery = time.Hour // armed, so a re-arm would show up as a cmd
	msg := c.lookNow()().(detectMsg)
	if !msg.manual {
		t.Fatal("r's look is not marked manual")
	}
	msg.key, msg.news = "none", session.DetectNews{}
	if cmd, _ := c.Handle(msg, ui.NewStyles(ui.ANSI)); cmd != nil {
		if _, tick := cmd().(detectTickMsg); tick {
			t.Error("a manual look re-armed the poll")
		}
	}
}

// A folder chosen while a job runs is refused, not switched under the job.
func TestSetSourceWhileBusyIsRefused(t *testing.T) {
	c, _ := newTestController()
	c.St.Source = "/old"
	c.St.Job = &session.JobStatus{Kind: session.JobRefresh, Pct: -1}
	c.SetSource("/new")
	if c.St.Source != "/old" || len(c.pending) != 0 {
		t.Errorf("busy SetSource changed things: source %q pending %v", c.St.Source, c.pending)
	}
}

// A question box that closes after the job has already asked the next one
// closes itself, not the new question.
func TestQuestionClosesItselfNotTheNext(t *testing.T) {
	c, _ := newTestController()
	m := tui.New(tui.Options{Tabs: c.Tabs, Hook: c.Handle})
	m.Update(tea.WindowSizeMsg{Width: 80, Height: 24})
	st := m.Styles()
	first := questionScreen(st, askReq{q: &session.Question{Title: "First?"}, reply: make(chan string, 1)})
	m.Update(tui.PushMsg{Screen: first})
	_, cmd := first.Update(enter) // answers; its Pop is still in flight
	second := questionScreen(st, askReq{q: &session.Question{Title: "Second?"}, reply: make(chan string, 1)})
	m.Update(tui.PushMsg{Screen: second})
	for _, msg := range drain(cmd) {
		m.Update(msg)
	}
	if !strings.Contains(m.View(), "Second?") {
		t.Error("the second question was closed by the first's Pop")
	}
	if strings.Contains(m.View(), "First?") {
		t.Error("the first question is still up")
	}
}

// drain runs a command and its sequences/batches, returning the messages.
func drain(cmd tea.Cmd) []tea.Msg {
	if cmd == nil {
		return nil
	}
	msg := cmd()
	var out []tea.Msg
	switch v := msg.(type) {
	case tea.BatchMsg:
		for _, c := range v {
			out = append(out, drain(c)...)
		}
	default:
		if fmt.Sprintf("%T", msg) == "tea.sequenceMsg" {
			for _, c := range sequenceCmds(msg) {
				out = append(out, drain(c)...)
			}
			return out
		}
		if msg != nil {
			out = append(out, msg)
		}
	}
	return out
}

// While a job runs, every tab shows what it is doing, and the panel fits
// at every size.
func TestJobPanelOnEveryTab(t *testing.T) {
	c := populated(t)
	c.St.Job = &session.JobStatus{Kind: session.JobSync, Pct: -1}
	c.jobStart, c.jobFrac, c.jobItem = c.now().Add(-95*time.Second), 0.4, "Artist C - Green (2024) with a "+strings.Repeat("long ", 20)+"name"
	for _, sz := range [][2]int{{30, 8}, {40, 12}, {80, 24}, {120, 40}, {200, 60}} {
		for tab := 0; tab < 3; tab++ {
			m := tui.New(tui.Options{Tabs: c.Tabs, Hook: c.Handle})
			m.Update(tea.WindowSizeMsg{Width: sz[0], Height: sz[1]})
			for i := 0; i < tab; i++ {
				m.Update(tea.KeyMsg{Type: tea.KeyTab})
			}
			out := m.View()
			lines := strings.Split(out, "\n")
			if len(lines) > sz[1] {
				t.Errorf("tab %d %dx%d: %d lines", tab, sz[0], sz[1], len(lines))
			}
			for i, l := range lines {
				if ui.Width(l) > sz[0] {
					t.Errorf("tab %d %dx%d: line %d is %d wide", tab, sz[0], sz[1], i, ui.Width(l))
				}
			}
			if sz[1] >= 24 && (!strings.Contains(out, "40%") || !strings.Contains(out, "1:35")) {
				t.Errorf("tab %d %dx%d: no progress shown:\n%s", tab, sz[0], sz[1], out)
			}
		}
	}
}
