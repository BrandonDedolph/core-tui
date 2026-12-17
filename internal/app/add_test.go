package app

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/BrandonDedolph/core-tui/internal/ui"
)

func TestPathCompletion(t *testing.T) {
	root := t.TempDir()
	for _, d := range []string{"Music", "Movies", "Downloads/Green (2024)", ".hidden"} {
		os.MkdirAll(filepath.Join(root, d), 0o755)
	}
	os.WriteFile(filepath.Join(root, "Mfile.txt"), nil, 0o644)
	st := ui.NewStyles(ui.ANSI)
	tab := tea.KeyMsg{Type: tea.KeyTab}

	s := newPathScreen(st, "t", "h", root+"/Do", nil)
	s.Update(tab)
	if got := string(s.text); got != root+"/Downloads/" {
		t.Errorf("one match: %q", got)
	}
	s.Update(tab)
	if got := string(s.text); got != root+"/Downloads/Green (2024)/" {
		t.Errorf("into it: %q", got)
	}

	s = newPathScreen(st, "t", "h", root+"/m", nil)
	s.Update(tab)
	if got := string(s.text); got != root+"/M" || len(s.cands) != 2 {
		t.Errorf("two matches: %q, candidates %v (a file is not one, in a folder box)", got, s.cands)
	}

	s = newPathScreen(st, "t", "h", root+"/", nil)
	s.Update(tab)
	for _, c := range s.cands {
		if c == ".hidden/" {
			t.Error("a hidden folder was offered without a leading dot typed")
		}
	}

	s = newPathScreen(st, "t", "h", root+"/Mf", nil)
	s.files = true
	s.Update(tab)
	if got := string(s.text); got != root+"/Mfile.txt" {
		t.Errorf("a file box completes files: %q", got)
	}
}

func TestUnquotePath(t *testing.T) {
	for in, want := range map[string]string{
		`'/home/me/Green (2024)'`:      "/home/me/Green (2024)",
		`"/home/me/Green (2024)"`:      "/home/me/Green (2024)",
		`/home/me/Green\ \(2024\)`:     "/home/me/Green (2024)",
		`file:///home/me/Green`:        "/home/me/Green",
		`  /plain/path  `:              "/plain/path",
		`/home/me/Rock\ \&\ Roll\[1\]`: "/home/me/Rock & Roll[1]",
	} {
		if got := unquotePath(in); got != want {
			t.Errorf("unquotePath(%q) = %q, want %q", in, got, want)
		}
	}
}

// The Add screen collects folders (no duplicates), drops one, and enter
// starts session's AddToIPod with exactly those folders.
func TestAddScreenStartsTheAdd(t *testing.T) {
	c, _ := newTestController()
	st := ui.NewStyles(ui.ANSI)
	c.Handle(c.detectNow()(), st)
	pump(t, c, st)
	if !c.mounted() {
		t.Fatal("the fake iPod is not mounted")
	}
	s := newAddScreen(c, st)
	a, b := t.TempDir(), t.TempDir()
	for _, p := range []string{a, b, a} {
		s.Update(addFolderMsg{s, p})
	}
	if len(s.folders) != 2 {
		t.Fatalf("folders %v", s.folders)
	}
	km := s.Keys()
	if bnd, ok := km.Lookup("d"); ok {
		bnd.Run() // drops b, the selected one
	}
	if len(s.folders) != 1 || s.folders[0] != a {
		t.Fatalf("after drop: %v", s.folders)
	}
	bnd, ok := s.Keys().Lookup("enter")
	if !ok {
		t.Fatal("enter is not enabled with a folder and an iPod")
	}
	bnd.Run()
	// The dry run happens, then the preview is asked; nothing to add here.
	var q askReq
	select {
	case q = <-c.asks:
	case <-time.After(3 * time.Second):
		t.Fatal("the add never asked its preview")
	}
	if q.q.Title != "Nothing to add" {
		t.Errorf("preview %q", q.q.Title)
	}
	q.reply <- ""
	pump(t, c, st)
	be := c.Be.(*fakeBackend)
	if len(be.syncs) != 1 {
		t.Fatalf("%d syncs, want the one dry run", len(be.syncs))
	}
	o := be.syncs[0]
	if !o.Add || !o.DryRun || o.Prune || len(o.Folders) != 1 || o.Folders[0] != a || o.Dst != "/run/media/ipod" {
		t.Errorf("the add was asked as %+v", o)
	}
}

// Tab on "~" and "~/" used to panic: the ~ was expanded before the split.
func TestPathCompletionFromHome(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	os.MkdirAll(filepath.Join(home, "Music"), 0o755)
	st := ui.NewStyles(ui.ANSI)
	for _, in := range []string{"~", "~/", "~/Mu", "~/Music/", "", "Mu", "/", "'~/Mu'", "~/nope/x"} {
		s := newPathScreen(st, "t", "h", in, nil)
		s.Update(tea.KeyMsg{Type: tea.KeyTab}) // must not panic
		if in == "~" || in == "~/" || in == "~/Mu" || in == "'~/Mu'" {
			if got := string(s.text); got != "~/Music/" {
				t.Errorf("%q + tab = %q, want ~/Music/", in, got)
			}
		}
	}
}
