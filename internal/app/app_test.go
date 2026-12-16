// Part of go-commander.

package app

import (
	"bytes"
	"errors"
	"strings"
	"testing"

	"github.com/disfinder/go-commander/internal/tty"
)

// noTerminal makes Main fail to open a terminal, as on a target without one.
func noTerminal() (tty.Screen, error) { return nil, tty.ErrNoTerminal }

func TestMainVersion(t *testing.T) {
	for _, flag := range []string{"--version", "-V"} {
		var out, errOut bytes.Buffer
		code := Main([]string{Name, flag}, &out, &errOut, noTerminal)
		if code != 0 {
			t.Errorf("%s: exit code %d", flag, code)
		}
		if out.String() != Name+" "+Version+"\n" {
			t.Errorf("%s: output %q", flag, out.String())
		}
		if errOut.Len() != 0 {
			t.Errorf("%s: unexpected stderr %q", flag, errOut.String())
		}
	}
}

func TestMainHelp(t *testing.T) {
	for _, flag := range []string{"--help", "-h"} {
		var out, errOut bytes.Buffer
		if code := Main([]string{Name, flag}, &out, &errOut, noTerminal); code != 0 {
			t.Errorf("%s: exit code %d", flag, code)
		}
		for _, want := range []string{"Usage: " + Name, "--version", "--help"} {
			if !strings.Contains(out.String(), want) {
				t.Errorf("%s: help lacks %q: %q", flag, want, out.String())
			}
		}
	}
}

func TestMainUnknownOption(t *testing.T) {
	var out, errOut bytes.Buffer
	code := Main([]string{Name, "--no-such-option"}, &out, &errOut, noTerminal)
	if code != 1 {
		t.Errorf("exit code %d, want 1", code)
	}
	if !strings.Contains(errOut.String(), "--no-such-option") {
		t.Errorf("stderr should name the option: %q", errOut.String())
	}
	if out.Len() != 0 {
		t.Errorf("unexpected stdout %q", out.String())
	}
}

func TestMainWithoutTerminal(t *testing.T) {
	var out, errOut bytes.Buffer
	code := Main([]string{Name}, &out, &errOut, noTerminal)
	if code != 1 {
		t.Errorf("exit code %d, want 1", code)
	}
	if !strings.Contains(errOut.String(), tty.ErrNoTerminal.Error()) {
		t.Errorf("stderr should explain the failure: %q", errOut.String())
	}
}

func TestMainOpenErrorIsReported(t *testing.T) {
	var out, errOut bytes.Buffer
	open := func() (tty.Screen, error) { return nil, errors.New("boom") }
	if code := Main([]string{Name}, &out, &errOut, open); code != 1 {
		t.Errorf("exit code %d, want 1", code)
	}
	if !strings.Contains(errOut.String(), "boom") {
		t.Errorf("stderr = %q", errOut.String())
	}
}

func TestMainRunsOnAScreenAndRestoresIt(t *testing.T) {
	scr := tty.NewMemScreen(40, 8)
	scr.Script().Snap("start").Resize(30, 6).Snap("resized").Key(tty.Char('x'), tty.F(10))

	var out, errOut bytes.Buffer
	open := func() (tty.Screen, error) { return scr, nil }
	if code := Main([]string{Name}, &out, &errOut, open); code != 0 {
		t.Fatalf("exit code %d, stderr %q", code, errOut.String())
	}
	if scr.Finis != 1 {
		t.Errorf("the terminal must be restored exactly once, Fini called %d times", scr.Finis)
	}
	if !scr.ScriptDone() {
		t.Errorf("the program stopped before the script ended")
	}

	start := strings.Split(scr.Snapshot("start"), "\n")
	if len(start) != 8 {
		t.Fatalf("start snapshot has %d lines", len(start))
	}
	if !strings.HasPrefix(start[0], "╭") || !strings.HasSuffix(start[0], "╮") || len([]rune(start[0])) != 40 {
		t.Errorf("top border: %q", start[0])
	}
	if !strings.HasPrefix(start[7], "╰") || !strings.HasSuffix(start[7], "╯") {
		t.Errorf("bottom border: %q", start[7])
	}
	if !strings.Contains(scr.Snapshot("start"), Name+" "+Version) {
		t.Errorf("banner missing:\n%s", scr.Snapshot("start"))
	}
	if !strings.Contains(scr.Snapshot("start"), "40x8") {
		t.Errorf("size missing:\n%s", scr.Snapshot("start"))
	}

	resized := strings.Split(scr.Snapshot("resized"), "\n")
	if len(resized) != 6 || len([]rune(resized[0])) != 30 {
		t.Errorf("after the resize the frame must follow the new size:\n%s", scr.Snapshot("resized"))
	}
	if !strings.Contains(scr.Snapshot("resized"), "30x6") {
		t.Errorf("new size missing:\n%s", scr.Snapshot("resized"))
	}
}
