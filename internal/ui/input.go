// Part of go-commander.
// SPDX-License-Identifier: GPL-3.0-or-later

package ui

import (
	"unicode"
	"unicode/utf8"

	"github.com/disfinder/go-commander/internal/text"
	"github.com/disfinder/go-commander/internal/tty"
)

// Input is a one-line text field.
//
// It starts out with its text selected as a whole, the way text fields in
// graphical programs do: typing replaces the text, Backspace clears it, and
// a cursor key keeps it and starts editing.
type Input struct {
	text   string
	cursor int  // byte offset in text, always between two characters
	offset int  // byte offset of the first character that is shown
	fresh  bool // the text is still selected as a whole
}

// NewInput returns an input field that holds text.
func NewInput(text string) *Input {
	return &Input{text: text, cursor: len(text), fresh: text != ""}
}

// Text returns what the field holds.
func (in *Input) Text() string { return in.text }

// next returns the offset behind the character that starts at offset i.
//
// A character is what the user sees as one: a letter with its accents, an
// emoji sequence. Something that cannot be drawn (it is shown as "?", see
// text.Clean) is a character of its own, so that it can be deleted.
func (in *Input) next(i int) int {
	rest := in.text[i:]
	if rest == "" {
		return i
	}
	drawable := 0
	for drawable < len(rest) {
		_, size := utf8.DecodeRuneInString(rest[drawable:])
		if piece := rest[drawable : drawable+size]; text.Clean(piece) != piece {
			break
		}
		drawable += size
	}
	if drawable == 0 {
		_, size := utf8.DecodeRuneInString(rest)
		return i + size
	}
	cluster, _, _ := text.NextCluster(rest[:drawable])
	return i + len(cluster)
}

// prev returns the offset of the character that ends at offset i.
func (in *Input) prev(i int) int {
	p := 0
	for q := 0; q < i; q = in.next(q) {
		p = q
	}
	return p
}

// columns returns the width of the text between two offsets as it is drawn.
func (in *Input) columns(from, to int) int {
	return text.Width(text.Clean(in.text[from:to]))
}

// cut removes the text between two offsets and leaves the cursor there.
func (in *Input) cut(from, to int) {
	in.text = in.text[:from] + in.text[to:]
	in.cursor = from
}

// wordStart returns where the word that ends at the cursor starts. Blanks and
// path separators end a word, so in a path a word is one of its parts.
func (in *Input) wordStart() int {
	separator := func(i int) bool {
		switch in.text[i] {
		case ' ', '/', '\\':
			return true
		}
		return false
	}
	i := in.cursor
	for i > 0 && separator(in.prev(i)) {
		i = in.prev(i)
	}
	for i > 0 && !separator(in.prev(i)) {
		i = in.prev(i)
	}
	return i
}

// HandleKey edits the text. It reports whether the key was an editing key;
// other keys (Enter, Tab, ...) are left to the caller.
func (in *Input) HandleKey(k tty.Key) bool {
	fresh := in.fresh
	if r, ok := k.Rune(); ok {
		if unicode.IsControl(r) {
			return false
		}
		if fresh {
			in.cut(0, len(in.text))
		}
		in.text = in.text[:in.cursor] + string(r) + in.text[in.cursor:]
		in.cursor += len(string(r))
		in.settle()
		in.fresh = false
		return true
	}

	// While the text is selected as a whole, a key that deletes anything
	// deletes all of it, and the cursor keys go to its ends.
	from, to := -1, -1
	switch k {
	case tty.Named(tty.KeyLeft):
		in.cursor = in.prev(in.cursor)
		if fresh {
			in.cursor = 0
		}
	case tty.Named(tty.KeyRight):
		in.cursor = in.next(in.cursor)
		if fresh {
			in.cursor = len(in.text)
		}
	case tty.Named(tty.KeyHome), tty.CtrlKey('a'):
		in.cursor = 0
	case tty.Named(tty.KeyEnd), tty.CtrlKey('e'):
		in.cursor = len(in.text)
	case tty.Named(tty.KeyBackspace):
		from, to = in.prev(in.cursor), in.cursor
	case tty.Named(tty.KeyDelete), tty.CtrlKey('d'):
		from, to = in.cursor, in.next(in.cursor)
	case tty.CtrlKey('k'):
		from, to = in.cursor, len(in.text)
	case tty.CtrlKey('u'):
		from, to = 0, in.cursor
	case tty.CtrlKey('w'):
		from, to = in.wordStart(), in.cursor
	default:
		return false
	}
	if from >= 0 {
		if fresh {
			from, to = 0, len(in.text)
		}
		in.cut(from, to)
	}
	in.settle()
	in.fresh = false
	return true
}

// settle moves the cursor, and the first character shown, to places between
// two characters, if an edit has left them inside one. That happens when
// text is put in or taken out next to something that joins with its
// neighbour: an accent after a letter, or the letters of a Korean syllable.
// The cursor goes to the end of the character it is in.
func (in *Input) settle() {
	in.cursor = min(in.cursor, len(in.text))
	in.offset = min(in.offset, in.cursor)
	shown := 0
	for p := 0; ; p = in.next(p) {
		if p <= in.offset {
			shown = p
		}
		if p >= in.cursor {
			in.cursor = p
			break
		}
	}
	in.offset = shown
}

// scroll chooses the first character to show in a field of the given width,
// so that the cursor is inside the field and no room is wasted.
func (in *Input) scroll(width int) {
	room := max(width-1, 1) // the cursor may stand behind the text
	in.settle()
	for in.offset < in.cursor && in.columns(in.offset, in.cursor) > room {
		in.offset = in.next(in.offset)
	}
	for in.offset > 0 {
		p := in.prev(in.offset)
		if in.columns(p, len(in.text)) > room {
			break
		}
		in.offset = p
	}
}

// Draw paints the field at x, y, width columns wide. fresh is the style of
// text that is still selected as a whole. A focused field shows the text
// cursor.
func (in *Input) Draw(c tty.Canvas, x, y, width int, field, fresh tty.Style, focused bool) {
	if width <= 0 {
		return
	}
	c = c.Sub(tty.Rect{X: x, Y: y, W: width, H: 1})
	c.Fill(tty.Rect{W: width, H: 1}, ' ', field)
	in.scroll(width)
	st := field
	if in.fresh {
		st = fresh
	}
	c.Text(0, 0, in.text[in.offset:], st)
	if focused {
		c.SetCursor(in.columns(in.offset, in.cursor), 0)
	}
}
