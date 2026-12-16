// Part of go-commander.

package ui

import (
	"testing"

	"github.com/disfinder/go-commander/internal/tty"
)

var (
	kLeft      = tty.Named(tty.KeyLeft)
	kRight     = tty.Named(tty.KeyRight)
	kHome      = tty.Named(tty.KeyHome)
	kEnd       = tty.Named(tty.KeyEnd)
	kBackspace = tty.Named(tty.KeyBackspace)
	kDelete    = tty.Named(tty.KeyDelete)
	kEnter     = tty.Named(tty.KeyEnter)
	kEsc       = tty.Named(tty.KeyEsc)
	kTab       = tty.Named(tty.KeyTab)
	kUp        = tty.Named(tty.KeyUp)
	kDown      = tty.Named(tty.KeyDown)
)

func chars(s string) []tty.Key {
	var keys []tty.Key
	for _, r := range s {
		keys = append(keys, tty.Char(r))
	}
	return keys
}

func seq(parts ...any) []tty.Key {
	var keys []tty.Key
	for _, p := range parts {
		switch p := p.(type) {
		case tty.Key:
			keys = append(keys, p)
		case string:
			keys = append(keys, chars(p)...)
		}
	}
	return keys
}

func TestInputEditing(t *testing.T) {
	accent := string(rune(0x301)) // a combining acute accent
	wide := string(rune(0x4e16))  // a double-width character
	tests := []struct {
		name   string
		start  string
		keys   []tty.Key
		want   string
		cursor int // byte offset
	}{
		{"nothing typed", "old", nil, "old", 3},
		{"typing replaces the text it finds", "old", seq("new"), "new", 3},
		{"End keeps the text", "old", seq(kEnd, "x"), "oldx", 4},
		{"Right keeps the text and goes to its end", "old", seq(kRight, "x"), "oldx", 4},
		{"Left keeps the text and goes to its start", "old", seq(kLeft, "x"), "xold", 1},
		{"Home keeps the text", "old", seq(kHome, "x"), "xold", 1},
		{"Backspace clears the text it finds", "old", seq(kBackspace), "", 0},
		{"Delete clears the text it finds", "old", seq(kDelete), "", 0},
		{"typing into an empty field", "", seq("abc"), "abc", 3},

		{"Backspace removes the character before the cursor", "abc", seq(kEnd, kBackspace), "ab", 2},
		{"Backspace at the start does nothing", "abc", seq(kHome, kBackspace), "abc", 0},
		{"Delete removes the character at the cursor", "abc", seq(kHome, kDelete), "bc", 0},
		{"Delete at the end does nothing", "abc", seq(kEnd, kDelete), "abc", 3},
		{"Ctrl-D deletes like Delete", "abc", seq(kHome, tty.CtrlKey('d')), "bc", 0},
		{"Left and Right move by one character", "abc", seq(kEnd, kLeft, kLeft, "x", kRight, "y"), "axbyc", 4},
		{"Left stops at the start", "abc", seq(kHome, kLeft, "x"), "xabc", 1},
		{"Right stops at the end", "abc", seq(kEnd, kRight, "x"), "abcx", 4},
		{"Ctrl-A is Home and Ctrl-E is End", "abc", seq(tty.CtrlKey('a'), "x", tty.CtrlKey('e'), "y"), "xabcy", 5},
		{"Ctrl-K cuts to the end", "abcdef", seq(kHome, kRight, kRight, tty.CtrlKey('k')), "ab", 2},
		{"Ctrl-U cuts to the start", "abcdef", seq(kEnd, kLeft, kLeft, tty.CtrlKey('u')), "ef", 0},
		{"Ctrl-K on the text it finds clears it", "abc", seq(tty.CtrlKey('k')), "", 0},

		{"Ctrl-W removes the last part of a path", "/usr/local/share", seq(kEnd, tty.CtrlKey('w')), "/usr/local/", 11},
		{"Ctrl-W twice", "/usr/local/share", seq(kEnd, tty.CtrlKey('w'), tty.CtrlKey('w')), "/usr/", 5},
		{"Ctrl-W removes a word and the blanks after it", "one two  ", seq(kEnd, tty.CtrlKey('w')), "one ", 4},
		{"Ctrl-W in the middle", "one two three", seq(kEnd, kLeft, kLeft, kLeft, kLeft, kLeft, kLeft, tty.CtrlKey('w')), "one  three", 4},
		{"Ctrl-W at the start does nothing", "abc", seq(kHome, tty.CtrlKey('w')), "abc", 0},

		{"a letter and its accent are one character for Left", "e" + accent + "x", seq(kEnd, kLeft, kLeft, "y"), "ye" + accent + "x", 1},
		{"a letter and its accent are one character for Backspace", "ae" + accent, seq(kEnd, kBackspace), "a", 1},
		{"a letter and its accent are one character for Delete", "e" + accent + "x", seq(kHome, kDelete), "x", 0},
		{"typing an accent after a letter", "", seq("e", tty.Char(0x301), "x"), "e" + accent + "x", 4},
		{"double-width characters", wide + wide, seq(kEnd, kLeft, "a"), wide + "a" + wide, 4},
		{"control characters cannot be typed", "", seq(tty.Char(0x01), tty.Char(0x7f), "a"), "a", 1},
		{"what cannot be drawn is a character of its own for Left", "a\x01b", seq(kEnd, kLeft, "x"), "a\x01xb", 3},
		{"what cannot be drawn is a character of its own for Backspace", "ab\x01", seq(kEnd, kBackspace), "ab", 2},
		{"a broken byte is a character of its own", "a\xffb", seq(kEnd, kLeft, kBackspace), "ab", 1},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			in := NewInput(tt.start)
			for _, k := range tt.keys {
				in.HandleKey(k)
			}
			if in.Text() != tt.want {
				t.Errorf("text = %q, want %q", in.Text(), tt.want)
			}
			if in.cursor != tt.cursor {
				t.Errorf("cursor = %d, want %d", in.cursor, tt.cursor)
			}
		})
	}
}

func TestInputSaysWhichKeysItUsed(t *testing.T) {
	in := NewInput("abc")
	for _, k := range seq("x", kLeft, kRight, kHome, kEnd, kBackspace, kDelete,
		tty.CtrlKey('a'), tty.CtrlKey('e'), tty.CtrlKey('k'), tty.CtrlKey('u'), tty.CtrlKey('w'), tty.CtrlKey('d')) {
		if !in.HandleKey(k) {
			t.Errorf("the input did not take %v", k)
		}
	}
	for _, k := range []tty.Key{kEnter, kEsc, kTab, kUp, kDown, tty.F(5), tty.AltKey('x'),
		tty.CtrlKey('x'), kTab.With(tty.Shift), tty.Named(tty.KeyPageUp), {}} {
		if in.HandleKey(k) {
			t.Errorf("the input took %v, which is not an editing key", k)
		}
	}
	if in.Text() != "" {
		t.Errorf("after the editing keys the text is %q, want it empty", in.Text())
	}
}

func drawInput(scr *tty.MemScreen, in *Input, width int, focused bool) {
	scr.HideCursor()
	in.Draw(tty.NewCanvas(scr), 1, 0, width, fieldStyle, freshStyle, focused)
	scr.Show()
}

var (
	fieldStyle = tty.Style{Attrs: tty.AttrUnderline}
	freshStyle = tty.Style{Attrs: tty.AttrReverse}
)

func TestInputDraw(t *testing.T) {
	scr := tty.NewMemScreen(12, 1)
	in := NewInput("hello")
	drawInput(scr, in, 10, true)

	if got := scr.Line(0); got != " hello" {
		t.Errorf("line = %q", got)
	}
	if x, y, visible := scr.Cursor(); !visible || x != 6 || y != 0 {
		t.Errorf("cursor = %d,%d visible=%v; want it after the text at 6,0", x, y, visible)
	}
	// The text that the next key replaces is drawn like a selection, and
	// the rest of the field like a field.
	if scr.StyleAt(1, 0) != freshStyle || scr.StyleAt(5, 0) != freshStyle {
		t.Errorf("the text is not drawn as a selection")
	}
	if scr.StyleAt(6, 0) != fieldStyle || scr.StyleAt(10, 0) != fieldStyle {
		t.Errorf("the empty part of the field is not drawn as a field")
	}
	if scr.StyleAt(0, 0) != (tty.Style{}) || scr.StyleAt(11, 0) != (tty.Style{}) {
		t.Errorf("the input drew outside its field")
	}

	in.HandleKey(kHome)
	drawInput(scr, in, 10, true)
	if scr.StyleAt(1, 0) != fieldStyle {
		t.Errorf("once a key was pressed the text is ordinary text")
	}
	if x, _, _ := scr.Cursor(); x != 1 {
		t.Errorf("cursor at %d after Home, want 1", x)
	}

	drawInput(scr, in, 10, false)
	if _, _, visible := scr.Cursor(); visible {
		t.Errorf("an input without focus must not show the cursor")
	}
}

func TestInputScrolls(t *testing.T) {
	scr := tty.NewMemScreen(12, 1)
	in := NewInput("abcdefghijklmnop")
	in.HandleKey(kEnd)

	// The cursor stands after the text, so one cell stays free for it.
	drawInput(scr, in, 10, true)
	if got := scr.Line(0); got != " hijklmnop" {
		t.Errorf("at the end the field shows %q", got)
	}
	if x, _, _ := scr.Cursor(); x != 10 {
		t.Errorf("cursor at %d, want 10", x)
	}

	// Moving left inside the visible part does not scroll.
	in.HandleKey(kLeft)
	in.HandleKey(kLeft)
	drawInput(scr, in, 10, true)
	if got := scr.Line(0); got != " hijklmnop" {
		t.Errorf("after two Lefts the field shows %q", got)
	}
	if x, _, _ := scr.Cursor(); x != 8 {
		t.Errorf("cursor at %d, want 8", x)
	}

	in.HandleKey(kHome)
	drawInput(scr, in, 10, true)
	if got := scr.Line(0); got != " abcdefghij" {
		t.Errorf("at the start the field shows %q", got)
	}

	// Deleting at the end brings hidden text back instead of leaving the
	// field half empty.
	in.HandleKey(kEnd)
	drawInput(scr, in, 10, true)
	for i := 0; i < 3; i++ {
		in.HandleKey(kBackspace)
	}
	drawInput(scr, in, 10, true)
	if got := scr.Line(0); got != " efghijklm" {
		t.Errorf("after deleting three characters the field shows %q", got)
	}
}

func TestInputDrawsWideAndUnprintableText(t *testing.T) {
	wide := string(rune(0x4e16))
	scr := tty.NewMemScreen(12, 1)

	in := NewInput("a\x01" + wide + "b")
	in.HandleKey(kEnd)
	drawInput(scr, in, 10, true)
	if got := scr.Line(0); got != " a?"+wide+"b" {
		t.Errorf("field shows %q", got)
	}
	if x, _, _ := scr.Cursor(); x != 6 {
		t.Errorf("cursor at %d, want 6: one for a, one for ?, two for the wide character, one for b", x)
	}

	// A field too narrow to show anything must not hang or panic.
	for _, width := range []int{2, 1, 0, -1} {
		drawInput(scr, in, width, true)
	}
}
