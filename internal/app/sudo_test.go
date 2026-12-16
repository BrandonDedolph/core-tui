package app

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// fakeSudo puts a `sudo` on PATH that records its arguments and exits
// with code. Nothing is elevated: the test must never reach the real one.
func fakeSudo(t *testing.T, code string) (argsFile string) {
	t.Helper()
	dir := t.TempDir()
	argsFile = filepath.Join(dir, "args")
	script := "#!/bin/sh\nfor a in \"$@\"; do printf '%s\\n' \"$a\"; done > '" + argsFile + "'\nexit " + code + "\n"
	if err := os.WriteFile(filepath.Join(dir, "sudo"), []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", dir+string(os.PathListSeparator)+os.Getenv("PATH"))
	return argsFile
}

// The script hands the CLI and its arguments to sudo untouched (a path
// with a space stays one argument), waits for Enter, and exits with
// sudo's code.
func TestSudoScriptPassesArgsAndExitCode(t *testing.T) {
	for _, code := range []string{"0", "3"} {
		argsFile := fakeSudo(t, code)
		cmd := sudoCommand("/opt/core tools/core", []string{"flash", "/tmp/my image.bin", "--yes", "--no-relaunch"})
		cmd.Stdin = strings.NewReader("\n")
		var out strings.Builder
		cmd.Stdout = &out
		err := cmd.Run()
		got := 0
		if ee, ok := err.(*exec.ExitError); ok {
			got = ee.ExitCode()
		} else if err != nil {
			t.Fatal(err)
		}
		if want := map[string]int{"0": 0, "3": 3}[code]; got != want {
			t.Errorf("exit %d, want %d", got, want)
		}
		b, _ := os.ReadFile(argsFile)
		want := "--\n/opt/core tools/core\nflash\n/tmp/my image.bin\n--yes\n--no-relaunch\n"
		if string(b) != want {
			t.Errorf("sudo got\n%q\nwant\n%q", b, want)
		}
		if !strings.Contains(out.String(), "Press Enter") {
			t.Errorf("no pause before going back:\n%s", out.String())
		}
	}
}

// Sudo, on a job's goroutine, waits for the UI goroutine's run and gets
// its exit code back.
func TestSudoHandoff(t *testing.T) {
	c, _ := newTestController()
	done := make(chan int, 1)
	go func() {
		code, _, err := c.Sudo("/opt/core", []string{"flash"})
		if err != nil {
			t.Error(err)
		}
		done <- code
	}()
	var r sudoReq
	select {
	case r = <-c.sudos:
	case <-time.After(2 * time.Second):
		t.Fatal("Sudo never asked the UI goroutine")
	}
	err := exec.Command("sh", "-c", "exit 4").Run()
	c.sudoDone(sudoDoneMsg{req: r, err: err})
	select {
	case code := <-done:
		if code != 4 {
			t.Errorf("code %d, want 4", code)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("the job never got its answer")
	}
}
