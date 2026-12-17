// Part of go-commander.
// SPDX-License-Identifier: GPL-3.0-or-later

package ui

import (
	"strings"
	"testing"

	"github.com/disfinder/go-commander/internal/theme"
	"github.com/disfinder/go-commander/internal/tty"
)

func deleteDialog() *Dialog {
	return &Dialog{
		Title:   "Delete",
		Text:    []string{`Delete "notes.txt"?`},
		Buttons: []Button{{Label: "Delete", Key: 'd'}, {Label: "Cancel", Key: 'c'}},
	}
}

func TestDialogPicture(t *testing.T) {
	d, scr := newDisplay(40, 10)
	scr.Script().Snap("open").Key(kEnter)
	deleteDialog().Run(d)

	wantBlock(t, scr.Snapshot("open"), `
╭ Delete ────────────────╮
│ Delete "notes.txt"?    │
│                        │
│ [ Delete ]  [ Cancel ] │
╰────────────────────────╯`)

	// It stands in the middle of the screen.
	lines := strings.Split(scr.Snapshot("open"), "\n")
	if len(lines) != 10 {
		t.Fatalf("the snapshot has %d lines, want 10", len(lines))
	}
	if !strings.HasPrefix(lines[2], "       ╭ Delete") || strings.TrimSpace(lines[1]) != "" || strings.TrimSpace(lines[7]) != "" {
		t.Errorf("the dialog is not centred:\n%s", scr.Snapshot("open"))
	}
}

func TestDialogKeys(t *testing.T) {
	shiftTab := kTab.With(tty.Shift)
	tests := []struct {
		name string
		keys []tty.Key
		want int
	}{
		{"Enter picks the button that has the focus", seq(kEnter), 0},
		{"Esc cancels", seq(kEsc), Cancelled},
		{"Tab moves on", seq(kTab, kEnter), 1},
		{"Tab goes round", seq(kTab, kTab, kEnter), 0},
		{"Shift-Tab goes back, round the start", seq(shiftTab, kEnter), 1},
		{"Right and Left move between buttons", seq(kRight, kEnter), 1},
		{"Left from the first button goes to the last", seq(kLeft, kEnter), 1},
		{"Right then Left", seq(kRight, kLeft, kEnter), 0},
		{"Down and Up move like Tab", seq(kDown, kEnter), 1},
		{"Up", seq(kDown, kUp, kEnter), 0},
		{"the letter of a button picks it", seq("c"), 1},
		{"the letter may be a capital", seq("D"), 0},
		{"Space presses the button that has the focus", seq(kTab, " "), 1},
		{"other keys do nothing", seq("x", tty.F(5), kHome, "c"), 1},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			d, scr := newDisplay(40, 10)
			scr.Script().Key(tt.keys...)
			if got := deleteDialog().Run(d); got != tt.want {
				t.Errorf("Run = %d, want %d", got, tt.want)
			}
			if !scr.ScriptDone() {
				t.Errorf("the dialog closed before the last key")
			}
		})
	}
}

func TestDialogLeavesTheDisplayAsItWas(t *testing.T) {
	d, scr := newDisplay(40, 10)
	d.Push(dots{})
	scr.Script().Snap("open").Key(kEsc)
	deleteDialog().Run(d)

	if !strings.Contains(scr.Snapshot("open"), "..╭ Delete ─") {
		t.Errorf("the dialog must lie on top of what was there:\n%s", scr.Snapshot("open"))
	}
	d.Draw()
	if strings.Contains(scr.Text(), "Delete") {
		t.Errorf("the dialog is still on the display after it closed:\n%s", scr.Text())
	}
}

func TestDialogFocusIsVisible(t *testing.T) {
	d, scr := newDisplay(40, 10)
	th := d.Theme
	dlg := deleteDialog()
	dlg.Default = 1
	scr.Script().Snap("open").Key(kEnter)
	if got := dlg.Run(d); got != 1 {
		t.Errorf("Enter on a dialog whose default is button 1 gave %d", got)
	}

	x, y := find(t, scr, "[ Cancel ]")
	if got := scr.StyleAt(x, y); got != th.Dialog.ButtonFocus {
		t.Errorf("the default button has style %+v, want the focus style", got)
	}
	x, y = find(t, scr, "[ Delete ]")
	if got := scr.StyleAt(x, y); got != th.Dialog.Button {
		t.Errorf("the other button has style %+v, want the plain button style", got)
	}
	// The letter that picks a button stands out, unless the button has the
	// focus.
	if got := scr.StyleAt(x+2, y); got != th.Dialog.ButtonKey {
		t.Errorf("the D of Delete has style %+v, want the key style", got)
	}
	if got := scr.StyleAt(x+3, y); got != th.Dialog.Button {
		t.Errorf("the e of Delete has style %+v, want the button style", got)
	}
	x, y = find(t, scr, "Cancel")
	if got := scr.StyleAt(x, y); got != th.Dialog.ButtonFocus {
		t.Errorf("the C of the focused button has style %+v, want the focus style", got)
	}
}

// The letter that is marked is the one a reader would expect: the start of
// a word if there is one, not just the first place the letter turns up.
func TestDialogMarksTheLetterAtTheStartOfAWord(t *testing.T) {
	d, scr := newDisplay(60, 10)
	th := d.Theme
	dlg := &Dialog{Title: "File exists", Buttons: []Button{
		{Label: "Replace", Key: 'r'}, {Label: "Replace all", Key: 'a'}, {Label: "Skip all", Key: 'k'},
	}}
	scr.Script().Key(kEsc)
	dlg.Run(d)

	x, y := find(t, scr, "Replace all")
	if got := scr.StyleAt(x+4, y); got != th.Dialog.Button {
		t.Errorf("the a of Replace is marked: %+v", got)
	}
	if got := scr.StyleAt(x+8, y); got != th.Dialog.ButtonKey {
		t.Errorf("the a of all is not marked: %+v", got)
	}
	if got := scr.StyleAt(x+9, y); got != th.Dialog.Button {
		t.Errorf("only one letter may be marked: %+v", got)
	}
	x, y = find(t, scr, "Skip all")
	if got := scr.StyleAt(x+1, y); got != th.Dialog.ButtonKey {
		t.Errorf("a letter inside a word is marked when no word starts with it: %+v", got)
	}
}

func TestDialogStyles(t *testing.T) {
	for _, alert := range []bool{false, true} {
		d, scr := newDisplay(40, 10)
		box := d.Theme.Dialog
		if alert {
			box = d.Theme.Alert
		}
		dlg := deleteDialog()
		dlg.Alert = alert
		scr.Script().Key(kEsc)
		dlg.Run(d)

		x, y := find(t, scr, "╭")
		if got := scr.StyleAt(x, y); got != box.Frame {
			t.Errorf("alert=%v: frame style %+v, want %+v", alert, got, box.Frame)
		}
		if got := scr.StyleAt(x+2, y); got != box.Title {
			t.Errorf("alert=%v: title style %+v, want %+v", alert, got, box.Title)
		}
		if got := scr.StyleAt(x+2, y+1); got != box.Text {
			t.Errorf("alert=%v: text style %+v, want %+v", alert, got, box.Text)
		}
	}
}

func copyDialog() *Dialog {
	return &Dialog{
		Title:   "Copy",
		Text:    []string{`Copy "a.txt" to:`},
		Input:   NewInput("/tmp/"),
		Buttons: []Button{{Label: "Copy", Key: 'c'}, {Label: "Cancel"}},
	}
}

func TestDialogWithInputPicture(t *testing.T) {
	d, scr := newDisplay(60, 12)
	scr.Script().Snap("open").Key(kEsc)
	copyDialog().Run(d)

	wantBlock(t, scr.Snapshot("open"), `
╭ Copy ────────────────────────────────────╮
│ Copy "a.txt" to:                         │
│ /tmp/                                    │
│                                          │
│           [ Copy ]  [ Cancel ]           │
╰──────────────────────────────────────────╯`)

	// The input has the focus: the cursor stands in it, after its text.
	x, y := find(t, scr, "/tmp/")
	if cx, cy, visible := scr.Cursor(); !visible || cx != x+5 || cy != y {
		t.Errorf("cursor = %d,%d visible=%v; want %d,%d", cx, cy, visible, x+5, y)
	}
	if got := scr.StyleAt(x+20, y); got != d.Theme.Dialog.Input {
		t.Errorf("the input field has style %+v", got)
	}
}

// A long text, such as a path, gets a wider field as far as the screen allows,
// so that it can be read without scrolling.
func TestDialogInputGrowsWithItsText(t *testing.T) {
	long := "/home/user/a/rather/long/path/to/some/place/far/down/the/tree/"
	if len(long) != 62 {
		t.Fatalf("the test text is %d long", len(long))
	}
	field := func(cols int) int {
		d, scr := newDisplay(cols, 12)
		dlg := &Dialog{Title: "Copy", Text: []string{"To:"}, Input: NewInput(long), Buttons: []Button{{Label: "Copy"}}}
		scr.Script().Snap("open").Key(kEsc)
		dlg.Run(d)
		return len([]rune(block(scr.Snapshot("open"))[0])) - 4
	}
	if got := field(100); got != 63 {
		t.Errorf("on a wide screen the field is %d wide, want 63: the text and a place for the cursor", got)
	}
	if got := field(50); got != 46 {
		t.Errorf("on a narrow screen the field is %d wide, want 46: what the screen allows", got)
	}
}

func TestDialogWithInputKeys(t *testing.T) {
	tests := []struct {
		name     string
		keys     []tty.Key
		want     int
		wantText string
	}{
		{"Enter in the input picks the default button", seq(kEnter), 0, "/tmp/"},
		{"typing goes to the input", seq("abc", kEnter), 0, "abc"},
		{"letters of buttons are text while the input has the focus", seq(kEnd, "c", kEnter), 0, "/tmp/c"},
		{"Esc cancels", seq("abc", kEsc), Cancelled, "abc"},
		{"Tab leaves the input", seq(kTab, kTab, kEnter), 1, "/tmp/"},
		{"Down leaves the input", seq(kDown, kEnter), 0, "/tmp/"},
		{"on a button its letter works", seq(kTab, kTab, "c"), 0, "/tmp/"},
		{"Shift-Tab from the input goes to the last button", seq(kTab.With(tty.Shift), kEnter), 1, "/tmp/"},
		{"Tab from the last button comes back to the input", seq(kTab, kTab, kTab, kEnd, "x", kEnter), 0, "/tmp/x"},
		{"Left and Right in the input move its cursor", seq(kLeft, kRight, "x", kEnter), 0, "/xtmp/"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			d, scr := newDisplay(60, 12)
			dlg := copyDialog()
			scr.Script().Key(tt.keys...)
			if got := dlg.Run(d); got != tt.want {
				t.Errorf("Run = %d, want %d", got, tt.want)
			}
			if got := dlg.Input.Text(); got != tt.wantText {
				t.Errorf("input text = %q, want %q", got, tt.wantText)
			}
		})
	}
}

func TestDialogCursorIsHiddenOnAButton(t *testing.T) {
	d, scr := newDisplay(60, 12)
	scr.Script().Key(kTab).Snap("button").Key(kEsc)
	copyDialog().Run(d)
	if _, _, visible := scr.Cursor(); visible {
		t.Errorf("the text cursor shows while a button has the focus")
	}
}

func TestDialogFollowsTheScreenSize(t *testing.T) {
	d, scr := newDisplay(60, 12)
	d.Push(sizeLabel{})
	scr.Script().Resize(30, 7).Snap("small").Key(kEsc)
	deleteDialog().Run(d)

	lines := strings.Split(scr.Snapshot("small"), "\n")
	if len(lines) != 7 {
		t.Fatalf("screen has %d lines", len(lines))
	}
	if !strings.HasPrefix(lines[1], "  ╭ Delete ─") || !strings.HasPrefix(lines[5], "  ╰─") {
		t.Errorf("the dialog is not in the middle of the new size:\n%s", scr.Snapshot("small"))
	}
}

func TestDialogWrapsOnANarrowScreen(t *testing.T) {
	d, scr := newDisplay(24, 12)
	dlg := &Dialog{
		Title: "File exists",
		Text:  []string{"The file /home/user/notes.txt is already there.", "", "Replace it?"},
		Buttons: []Button{
			{Label: "Replace", Key: 'r'}, {Label: "Skip", Key: 's'}, {Label: "Stop", Key: 't'},
		},
	}
	scr.Script().Snap("open").Key(kEsc)
	dlg.Run(d)

	wantBlock(t, scr.Snapshot("open"), `
╭ File exists ─────────╮
│ The file             │
│ /home/user/notes.txt │
│ is already there.    │
│                      │
│ Replace it?          │
│                      │
│     [ Replace ]      │
│  [ Skip ]  [ Stop ]  │
╰──────────────────────╯`)
}

func TestDialogOnATinyScreenDoesNotPanic(t *testing.T) {
	for _, size := range [][2]int{{0, 0}, {1, 1}, {3, 2}, {5, 3}, {10, 4}, {200, 1}} {
		d, scr := newDisplay(size[0], size[1])
		scr.Script().Key(kTab, kEsc)
		copyDialog().Run(d)
	}
}

func TestDialogWithoutButtonsClosesOnEnterAndEsc(t *testing.T) {
	d, scr := newDisplay(40, 10)
	dlg := &Dialog{Title: "Note", Text: []string{"Nothing to do."}}
	scr.Script().Snap("open").Key(kEnter)
	if got := dlg.Run(d); got != Cancelled {
		t.Errorf("Enter on a dialog without buttons gave %d, want Cancelled", got)
	}
	wantBlock(t, scr.Snapshot("open"), `
╭ Note ──────────╮
│ Nothing to do. │
╰────────────────╯`)
}

func TestDialogWhenTheTerminalIsGone(t *testing.T) {
	d := NewDisplay(gone{tty.NewMemScreen(40, 10)}, theme.Default())
	if got := deleteDialog().Run(d); got != Cancelled {
		t.Errorf("Run = %d, want Cancelled", got)
	}
}

func TestPrompt(t *testing.T) {
	d, scr := newDisplay(60, 12)
	scr.Script().Snap("open").Key(seq("docs", kEnter)...)
	got, ok := Prompt(d, "New directory", "Name:", "", "Create")
	if !ok || got != "docs" {
		t.Errorf("Prompt = %q, %v; want docs, true", got, ok)
	}
	wantBlock(t, scr.Snapshot("open"), `
╭ New directory ───────────────────────────╮
│ Name:                                    │
│                                          │
│                                          │
│          [ Create ]  [ Cancel ]          │
╰──────────────────────────────────────────╯`)

	for name, keys := range map[string][]tty.Key{
		"Esc":               seq("docs", kEsc),
		"the Cancel button": seq("docs", kTab, kTab, kEnter),
	} {
		d, scr := newDisplay(60, 12)
		scr.Script().Key(keys...)
		if got, ok := Prompt(d, "New directory", "Name:", "", "Create"); ok {
			t.Errorf("%s: Prompt = %q, true; want it cancelled", name, got)
		}
	}
}

func TestMessage(t *testing.T) {
	d, scr := newDisplay(60, 12)
	scr.Script().Snap("open").Key(kEnter)
	Message(d, true, "Cannot open the directory", "/root: permission denied")
	wantBlock(t, scr.Snapshot("open"), `
╭ Cannot open the directory ╮
│ /root: permission denied  │
│                           │
│          [ OK ]           │
╰───────────────────────────╯`)

	x, y := find(t, scr, "╭")
	if got := scr.StyleAt(x, y); got != d.Theme.Alert.Frame {
		t.Errorf("an alert message must use the alert look")
	}
}

func TestConfirm(t *testing.T) {
	for keys, want := range map[string]bool{"\r": true, "d": true, "c": false, "\x1b": false} {
		d, scr := newDisplay(60, 12)
		switch keys {
		case "\r":
			scr.Script().Key(kEnter)
		case "\x1b":
			scr.Script().Key(kEsc)
		default:
			scr.Script().Text(keys)
		}
		if got := Confirm(d, "Delete", []string{`Delete "a"?`}, "Delete"); got != want {
			t.Errorf("keys %q: Confirm = %v, want %v", keys, got, want)
		}
	}
}
