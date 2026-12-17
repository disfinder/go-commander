// Part of go-commander.
// SPDX-License-Identifier: GPL-3.0-or-later

package theme

import (
	"testing"

	"github.com/disfinder/go-commander/internal/text"
	"github.com/disfinder/go-commander/internal/tty"
)

var allKinds = []Kind{File, Dir, Link, BrokenLink, Exec, Special}

func TestRowStyle(t *testing.T) {
	red, green, blue := tty.Palette(1), tty.Palette(2), tty.Palette(4)
	th := &Theme{
		Marked:         tty.Style{Fg: green, Attrs: tty.AttrBold},
		Cursor:         Bar{Style: tty.Style{Bg: blue, Attrs: tty.AttrReverse}, KeepFg: true},
		CursorMarked:   Bar{Style: tty.Style{Fg: red, Bg: green}},
		CursorInactive: Bar{Style: tty.Style{Attrs: tty.AttrDim}, KeepFg: true},
	}
	th.Kinds[File] = tty.Style{}
	th.Kinds[Dir] = tty.Style{Fg: red, Attrs: tty.AttrBold}
	th.Kinds[Special] = tty.Style{Fg: green, Bg: red}

	tests := []struct {
		name                   string
		kind                   Kind
		marked, cursor, active bool
		want                   tty.Style
	}{
		{"a plain row has the colour of its kind", Dir, false, false, true,
			tty.Style{Fg: red, Attrs: tty.AttrBold}},
		{"the panel without focus draws plain rows the same way", Dir, false, false, false,
			tty.Style{Fg: red, Attrs: tty.AttrBold}},
		{"a marked row has the marked colour, whatever its kind", Dir, true, false, true,
			tty.Style{Fg: green, Attrs: tty.AttrBold}},
		{"a bar that keeps the foreground adds its background and attributes", Dir, false, true, true,
			tty.Style{Fg: red, Bg: blue, Attrs: tty.AttrBold | tty.AttrReverse}},
		{"a bar that does not keep the foreground replaces the style", Dir, true, true, true,
			tty.Style{Fg: red, Bg: green}},
		{"without focus the cursor is the inactive bar", Dir, false, true, false,
			tty.Style{Fg: red, Attrs: tty.AttrBold | tty.AttrDim}},
		{"without focus a marked row under the cursor keeps the marked colour", Dir, true, true, false,
			tty.Style{Fg: green, Attrs: tty.AttrBold | tty.AttrDim}},
		{"an unknown kind is drawn as a plain file", Kind(99), false, false, true, tty.Style{}},
		{"a bar without a background of its own leaves the row's alone", Special, false, true, false,
			tty.Style{Fg: green, Bg: red, Attrs: tty.AttrDim}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := th.RowStyle(tt.kind, tt.marked, tt.cursor, tt.active); got != tt.want {
				t.Errorf("RowStyle = %+v, want %+v", got, tt.want)
			}
		})
	}
}

func TestDefaultIsAFreshCopy(t *testing.T) {
	a, b := Default(), Default()
	if a == b {
		t.Fatalf("Default must return a new Theme every time")
	}
	a.Text = tty.Style{Fg: tty.Palette(9)}
	if b.Text == a.Text {
		t.Errorf("changing one default theme changed another")
	}
}

// The default theme must keep things apart that the user has to tell apart.
func TestDefaultThemeDistinctions(t *testing.T) {
	th := Default()
	if th.Name == "" {
		t.Errorf("the default theme has no name")
	}
	for _, k := range allKinds {
		plain := th.RowStyle(k, false, false, true)
		if th.RowStyle(k, false, true, true) == plain {
			t.Errorf("kind %d: the cursor row looks like a plain row", k)
		}
		if th.RowStyle(k, true, false, true) == plain {
			t.Errorf("kind %d: a marked row looks like a plain row", k)
		}
		if th.RowStyle(k, false, true, false) == th.RowStyle(k, false, true, true) {
			t.Errorf("kind %d: the cursor looks the same with and without focus", k)
		}
	}
	for _, k := range allKinds[1:] {
		if th.Kinds[k] == th.Kinds[File] {
			t.Errorf("kind %d is drawn like a plain file", k)
		}
	}
	if th.Frame == th.FrameActive {
		t.Errorf("the frame of the active panel looks like the other one")
	}
	for name, box := range map[string]Box{"dialog": th.Dialog, "alert": th.Alert} {
		if box.Button == box.ButtonFocus {
			t.Errorf("%s: the focused button looks like the others", name)
		}
		if box.Input == box.Text {
			t.Errorf("%s: an input field cannot be told from text", name)
		}
		if box.InputFresh == box.Input {
			t.Errorf("%s: text that the next key replaces looks like any text", name)
		}
	}
	if th.Dialog.Frame == th.Alert.Frame {
		t.Errorf("an alert looks like any dialog")
	}
	if th.Border.Horizontal == 0 || th.Border.TopLeft == 0 {
		t.Errorf("the default theme has no border characters")
	}
	if th.GaugeDone == 0 || th.GaugeRest == 0 || th.GaugeDone == th.GaugeRest {
		t.Errorf("the gauge characters are missing or equal")
	}
}

// On a terminal set up for East Asian text, the characters that frames are
// usually drawn with are two columns wide. A frame drawn with them would
// overwrite itself, so plain characters take their place.
func TestFramesWhereLineCharactersAreWide(t *testing.T) {
	before := text.EastAsianWidth()
	text.UseEastAsianWidth(true)
	t.Cleanup(func() { text.UseEastAsianWidth(before) })

	check := func(name string, th *Theme) {
		t.Helper()
		if th.Border != tty.BorderASCII || th.DialogBorder != tty.BorderASCII {
			t.Errorf("%s: borders %q and %q, want the plain ones", name, string(th.Border.TopLeft), string(th.DialogBorder.TopLeft))
		}
		if text.Width(string(th.GaugeDone)) != 1 || text.Width(string(th.GaugeRest)) != 1 || th.GaugeDone == th.GaugeRest {
			t.Errorf("%s: gauge characters %q and %q", name, th.GaugeDone, th.GaugeRest)
		}
	}
	check("the built-in theme", Default())
	skin, err := FromSkin([]byte("[Lines]\nhoriz = ─\nvert = │\nlefttop = ┌\n"))
	if err != nil {
		t.Fatal(err)
	}
	check("a skin with line characters", skin)

	// A skin whose lines are plain keeps them.
	plain, err := FromSkin([]byte("[Lines]\nhoriz = =\nvert = !\nlefttop = 1\nrighttop = 2\nleftbottom = 3\nrightbottom = 4\n" +
		"leftmiddle = 5\nrightmiddle = 6\ntopmiddle = 7\nbottommiddle = 8\ncross = 9\n"))
	if err != nil {
		t.Fatal(err)
	}
	if plain.Border.Horizontal != '=' || plain.Border.Cross != '9' {
		t.Errorf("a skin with plain line characters lost them: %+v", plain.Border)
	}
}
