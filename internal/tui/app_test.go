package tui

import (
	"reflect"
	"strings"
	"testing"
	"time"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/BrandonDedolph/core-tui/internal/ui"
)

// harness drives the real model synchronously, the way Bubble Tea would,
// with no terminal: no teatest, no golden files.
type harness struct {
	t     *testing.T
	m     *Model
	now   time.Time
	job   bool // what Options.JobRunning says
	quit  bool // a tea.QuitMsg came out
	ticks int  // timer messages seen and not delivered
}

// instant is a Ticker that answers at once: tea.Tick would block the test
// for the whole interval.
func instant(_ time.Duration, fn func(time.Time) tea.Msg) tea.Cmd {
	return func() tea.Msg { return fn(time.Time{}) }
}

func newHarness(t *testing.T, w, h int) *harness {
	hs := &harness{t: t, now: time.Date(2026, 12, 1, 12, 0, 0, 0, time.UTC)}
	hs.m = New(Options{
		Now:        func() time.Time { return hs.now },
		Tick:       instant,
		JobRunning: func() bool { return hs.job },
	})
	hs.drive(hs.m.Init())
	hs.send(tea.WindowSizeMsg{Width: w, Height: h})
	return hs
}

func (hs *harness) send(msg tea.Msg) {
	_, cmd := hs.m.Update(msg)
	hs.drive(cmd)
}

// drive runs a command chain, feeding each message back to Update. It
// unpacks tea.Batch and tea.Sequence (whose type is unexported, so by
// reflection) and stops at timer messages, which a real program would
// deliver later — the tests that care about them deliver them by hand.
func (hs *harness) drive(cmd tea.Cmd) {
	for i := 0; cmd != nil && i < 20; i++ {
		msg := cmd()
		if cmds, ok := cmdList(msg); ok {
			for _, c := range cmds {
				hs.drive(c)
			}
			return
		}
		switch msg.(type) {
		case ui.SpinMsg, ui.NotesWakeMsg:
			hs.ticks++
			return
		case tea.QuitMsg:
			hs.quit = true
			return
		}
		_, cmd = hs.m.Update(msg)
	}
}

// cmdList is the commands a tea.Batch or tea.Sequence message carries.
func cmdList(msg tea.Msg) ([]tea.Cmd, bool) {
	if b, ok := msg.(tea.BatchMsg); ok {
		return b, true
	}
	v := reflect.ValueOf(msg)
	if !v.IsValid() || v.Kind() != reflect.Slice || v.Type().Elem() != reflect.TypeOf(tea.Cmd(nil)) {
		return nil, false
	}
	cmds := make([]tea.Cmd, v.Len())
	for i := range cmds {
		cmds[i] = v.Index(i).Interface().(tea.Cmd)
	}
	return cmds, true
}

func (hs *harness) keys(ks ...tea.KeyMsg) {
	for _, k := range ks {
		hs.send(k)
	}
}

func (hs *harness) view() string { return hs.m.View() }

func runes(s string) tea.KeyMsg { return tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune(s)} }

var (
	enter    = tea.KeyMsg{Type: tea.KeyEnter}
	esc      = tea.KeyMsg{Type: tea.KeyEsc}
	tab      = tea.KeyMsg{Type: tea.KeyTab}
	shiftTab = tea.KeyMsg{Type: tea.KeyShiftTab}
	ctrlC    = tea.KeyMsg{Type: tea.KeyCtrlC}
)

func TestTabsAndEmptyStates(t *testing.T) {
	hs := newHarness(t, 100, 30)
	v := hs.view()
	if !strings.Contains(v, "Select+Play") || !strings.Contains(v, "Looking…") {
		t.Errorf("Library's empty state:\n%s", v)
	}
	hs.keys(runes("2"))
	if v := hs.view(); !strings.Contains(v, "Nothing checked yet") || !strings.Contains(v, "check") {
		t.Errorf("Fix tab:\n%s", v)
	}
	hs.keys(tab)
	if hs.m.tab != 2 || !strings.Contains(hs.view(), "install Core") {
		t.Errorf("tab → Summary (%d)", hs.m.tab)
	}
	hs.keys(tab)
	if hs.m.tab != 0 {
		t.Errorf("tab wraps (%d)", hs.m.tab)
	}
	hs.keys(shiftTab)
	if hs.m.tab != 2 {
		t.Errorf("shift+tab wraps back (%d)", hs.m.tab)
	}
	hs.keys(runes("1"))
	if hs.m.tab != 0 {
		t.Error("1 → Library")
	}
}

func TestEveryKeymapIsValid(t *testing.T) {
	hs := newHarness(t, 100, 30)
	for i := range hs.m.tabs {
		hs.m.setTab(i)
		if err := hs.m.tabs[i].Keys().Validate(); err != nil {
			t.Errorf("tab %d: %v", i, err)
		}
		if err := hs.m.appKeys().Validate(); err != nil {
			t.Errorf("app keys: %v", err)
		}
	}
}

func TestSpinnerOnlyWhereItSpins(t *testing.T) {
	hs := newHarness(t, 100, 30)
	if !hs.m.spin.Running() {
		t.Fatal("Library's spinner isn't running")
	}
	before := hs.view()
	hs.send(ui.SpinMsg{})
	if hs.view() == before {
		t.Error("a spin tick didn't move the frame")
	}
	hs.keys(runes("2")) // Fix has no spinner: the next tick is the last
	hs.send(ui.SpinMsg{})
	if hs.m.spin.Running() {
		t.Error("the spinner kept ticking on a tab with nothing spinning")
	}
	hs.keys(runes("1"))
	if !hs.m.spin.Running() {
		t.Error("back on Library, the spinner restarts")
	}
}

func TestHelpPopupFromKeymap(t *testing.T) {
	hs := newHarness(t, 120, 40)
	hs.keys(runes("2"), runes("?"))
	v := hs.view()
	for _, want := range []string{"Keys", "Fix", "check the music folder", "fix everything", "next tab", "quit"} {
		if !strings.Contains(v, want) {
			t.Errorf("help lacks %q:\n%s", want, v)
		}
	}
	if !strings.Contains(strings.Split(v, "\n")[0], "core") {
		t.Error("the header is hidden behind help")
	}
	hs.keys(runes("x")) // any key closes help
	if len(hs.m.stack) != 0 {
		t.Error("help didn't close")
	}
	if hs.quit {
		t.Error("closing help quit the app")
	}
}

func TestEscBacksOutAndQInPopupIsBack(t *testing.T) {
	hs := newHarness(t, 120, 40)
	hs.keys(runes("l"))
	if len(hs.m.stack) != 1 || !strings.Contains(hs.view(), "Nothing has run yet") {
		t.Fatalf("log popup:\n%s", hs.view())
	}
	hs.keys(runes("q"))
	if len(hs.m.stack) != 0 || hs.quit {
		t.Error("q in a popup is back, not quit")
	}
	hs.keys(runes("l"), esc)
	if len(hs.m.stack) != 0 {
		t.Error("esc didn't back out")
	}
	hs.send(NoteMsg{"x", ui.NoteErr, "can't read Album\x1b[2J"})
	v := hs.view()
	if !strings.Contains(v, "can't read Album") || !strings.Contains(v, "· esc") || strings.Contains(v, "\x1b[2J") {
		t.Errorf("error note:\n%q", v)
	}
	hs.keys(esc)
	if hs.m.notes.Len() != 0 {
		t.Error("esc on the main screen dismisses notes")
	}
}

func TestQuit(t *testing.T) {
	hs := newHarness(t, 100, 30)
	hs.keys(runes("q"))
	if !hs.quit {
		t.Error("q didn't quit with no job running")
	}

	hs = newHarness(t, 100, 30)
	hs.job = true
	hs.keys(runes("q"))
	if hs.quit || !strings.Contains(hs.view(), "Quit while a job runs?") {
		t.Fatalf("q with a job running must ask:\n%s", hs.view())
	}
	hs.keys(runes("q"), runes("1"), runes("y")) // not answers: the dialog is modal
	if hs.quit || hs.m.tab != 0 || len(hs.m.stack) != 1 {
		t.Error("a key that isn't a choice answered the quit question")
	}
	hs.keys(esc)
	if hs.quit || len(hs.m.stack) != 0 || !strings.Contains(hs.view(), "Cancelled") {
		t.Errorf("esc keeps the job:\n%s", hs.view())
	}
	hs.keys(runes("q"), runes("Q"))
	if !hs.quit {
		t.Error("Q quits anyway")
	}

	hs = newHarness(t, 100, 30)
	hs.job = true
	hs.keys(ctrlC)
	if hs.quit {
		t.Error("ctrl+c with a job running must ask first")
	}
	hs.keys(ctrlC)
	if !hs.quit {
		t.Error("a second ctrl+c quits")
	}
}

func TestTypedConfirm(t *testing.T) {
	hs := newHarness(t, 120, 40)
	hs.keys(runes("3"), runes("W"))
	if !strings.Contains(hs.view(), "type write to confirm") {
		t.Fatalf("typed confirm:\n%s", hs.view())
	}
	hs.keys(enter)
	if len(hs.m.stack) != 1 {
		t.Fatal("enter was accepted before the word was typed")
	}
	hs.keys(runes("q"), runes("?"), runes("1")) // typed into the box, not app keys
	if hs.quit || hs.m.tab != 2 || len(hs.m.stack) != 1 {
		t.Fatal("letters typed into the box reached the app's keys")
	}
	for range 3 {
		hs.keys(tea.KeyMsg{Type: tea.KeyBackspace})
	}
	for _, r := range "write" {
		hs.keys(runes(string(r)))
	}
	hs.keys(enter)
	if len(hs.m.stack) != 0 || !strings.Contains(hs.view(), "Installing isn't wired up yet") {
		t.Errorf("after typing write:\n%s", hs.view())
	}
}

func TestCapitalConfirm(t *testing.T) {
	hs := newHarness(t, 120, 40)
	hs.keys(runes("2"), runes("F"))
	v := hs.view()
	if !strings.Contains(v, "Fix everything?") || !strings.Contains(v, "fix all") || !strings.Contains(v, "cancel") {
		t.Fatalf("confirm box:\n%s", v)
	}
	hs.keys(runes("f"))
	if len(hs.m.stack) != 1 {
		t.Error("lowercase f answered a capital-F question")
	}
	hs.keys(runes("F"))
	if len(hs.m.stack) != 0 || !strings.Contains(hs.view(), "Fixing isn't wired up yet") {
		t.Errorf("F:\n%s", hs.view())
	}
}

// TestLayoutSweep is the size-sweep property test: at every size, on
// every tab, with and without each kind of popup, the screen is exactly H
// lines, none wider than W, and the header is line 0.
func TestLayoutSweep(t *testing.T) {
	sizes := [][2]int{{30, 8}, {40, 10}, {60, 16}, {79, 24}, {80, 24}, {89, 25}, {90, 26}, {100, 30}, {109, 30}, {110, 30}, {139, 40}, {140, 40}, {200, 50}, {240, 70}}
	popups := []struct {
		name string
		open []tea.KeyMsg
	}{
		{"none", nil},
		{"help", []tea.KeyMsg{runes("?")}},
		{"log", []tea.KeyMsg{runes("l")}},
		{"confirm", []tea.KeyMsg{runes("2"), runes("F")}},
		{"typed", []tea.KeyMsg{runes("3"), runes("W")}},
	}
	long := strings.Repeat("a very long album name ", 6)
	for _, sz := range sizes {
		W, H := sz[0], sz[1]
		for tabN := range 3 {
			for _, p := range popups {
				hs := newHarness(t, W, H)
				hs.send(StatusMsg{[]ui.Segment{
					{Text: hs.m.st.Bad.Render("✗ write failed"), Keep: true},
					{Text: "Core 0.9.2"}, {Text: "12.3 GiB free"}, {Text: "Brandon's iPod"},
				}})
				hs.send(NoteMsg{"a", ui.NoteBusy, "copying " + long})
				hs.send(NoteMsg{"b", ui.NoteErr, long})
				hs.m.setTab(tabN)
				hs.keys(p.open...)
				lines := strings.Split(hs.view(), "\n")
				where := func() string { return strings.Join([]string{p.name, string(rune('0' + tabN))}, " tab ") }
				if len(lines) > H {
					t.Errorf("%dx%d %s: %d lines", W, H, where(), len(lines))
				}
				for i, l := range lines {
					if w := ui.Width(l); w > W {
						t.Errorf("%dx%d %s: line %d is %d wide: %q", W, H, where(), i, w, l)
						break
					}
				}
				if !strings.Contains(lines[0], "write failed") {
					t.Errorf("%dx%d %s: health not on line 0: %q", W, H, where(), lines[0])
				}
				if W >= 60 && !strings.Contains(lines[0], "core") {
					t.Errorf("%dx%d %s: no brand on line 0: %q", W, H, where(), lines[0])
				}
				all := strings.Join(lines, "\n")
				if (p.name == "confirm" || p.name == "typed") && W >= 40 && H >= 10 && !strings.Contains(all, "cancel") {
					t.Errorf("%dx%d %s: the question lost its cancel key:\n%s", W, H, where(), all)
				}
				if p.name == "none" && !strings.Contains(lines[len(lines)-1], "help") {
					t.Errorf("%dx%d %s: no ? help on the last line: %q", W, H, where(), lines[len(lines)-1])
				}
				// and closing the popup leaves a whole main screen
				if p.open != nil {
					hs.keys(esc)
					if len(hs.m.stack) != 0 {
						t.Errorf("%dx%d %s: esc didn't close it", W, H, where())
					}
					if n := len(strings.Split(hs.view(), "\n")); n != H {
						t.Errorf("%dx%d %s closed: %d lines", W, H, where(), n)
					}
				}
			}
		}
	}
}
