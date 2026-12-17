// Part of go-commander.
// SPDX-License-Identifier: GPL-3.0-or-later

package ui

import (
	"unicode"
	"unicode/utf8"

	"github.com/disfinder/go-commander/internal/text"
	"github.com/disfinder/go-commander/internal/theme"
	"github.com/disfinder/go-commander/internal/tty"
)

// Button is a button of a dialog.
type Button struct {
	Label string
	// Key is a letter that picks the button when it is typed, in either
	// case. Zero means the button has no such letter.
	Key rune
}

// Cancelled is what Dialog.Run returns when the dialog was closed with Escape.
const Cancelled = -1

// Dialog is a box in the middle of the screen with a title, some text,
// optionally an input field, and a row of buttons.
type Dialog struct {
	Title   string
	Text    []string // lines; a line that is too long is wrapped
	Input   *Input   // nil for a dialog without an input field
	Buttons []Button
	Alert   bool // the dialog reports a problem and is drawn to stand out
	// Default is the button that has the focus at first, and the button
	// that Enter picks while the input field has the focus.
	Default int

	focus int // a button, or onInput
}

const (
	onInput    = -1 // the focus is in the input field
	inputWidth = 40 // the least width a dialog with an input field asks for
	buttonGap  = 2  // blank columns between two buttons
)

func buttonWidth(b Button) int { return text.Width(text.Clean(b.Label)) + len("[  ]") }

// Run shows the dialog on top of what the display shows and handles keys
// until the dialog closes. It returns the index of the button that was
// picked, or Cancelled.
//
// Tab, Shift-Tab and the arrow keys move the focus. Enter picks the button
// that has the focus, or the default button while the input field has it.
// Space also presses a focused button, and so does the button's letter.
func (d *Dialog) Run(disp *Display) int {
	d.focus = min(max(d.Default, 0), max(len(d.Buttons)-1, 0))
	if d.Input != nil {
		d.focus = onInput
	}
	disp.Push(d)
	defer disp.Pop()
	for {
		k, ok := disp.ReadKey()
		if !ok {
			return Cancelled
		}
		if done, result := d.handleKey(k); done {
			return result
		}
	}
}

// moveFocus moves the focus by delta places, going round at the ends.
func (d *Dialog) moveFocus(delta int) {
	first := 0
	if d.Input != nil {
		first = onInput
	}
	count := len(d.Buttons) - first
	if count > 0 {
		d.focus = first + ((d.focus-first+delta)%count+count)%count
	}
}

func (d *Dialog) handleKey(k tty.Key) (done bool, result int) {
	switch k {
	case tty.Named(tty.KeyEsc):
		return true, Cancelled
	case tty.Named(tty.KeyEnter):
		switch {
		case len(d.Buttons) == 0:
			return true, Cancelled
		case d.focus == onInput:
			return true, min(max(d.Default, 0), len(d.Buttons)-1)
		}
		return true, d.focus
	case tty.Named(tty.KeyTab), tty.Named(tty.KeyDown):
		d.moveFocus(1)
		return false, 0
	case tty.Named(tty.KeyTab).With(tty.Shift), tty.Named(tty.KeyUp):
		d.moveFocus(-1)
		return false, 0
	}

	if d.focus == onInput {
		d.Input.HandleKey(k)
		return false, 0
	}

	switch k {
	case tty.Named(tty.KeyLeft):
		d.moveFocus(-1)
	case tty.Named(tty.KeyRight):
		d.moveFocus(1)
	case tty.Char(' '):
		if d.focus < len(d.Buttons) {
			return true, d.focus
		}
	default:
		if r, ok := k.Rune(); ok {
			for i, b := range d.Buttons {
				if b.Key != 0 && unicode.ToLower(b.Key) == unicode.ToLower(r) {
					return true, i
				}
			}
		}
	}
	return false, 0
}

// dialogLayout is where the parts of a dialog go on a screen of some size.
type dialogLayout struct {
	inner  int      // the width of the text area
	lines  []string // the text, wrapped
	rows   [][]int  // the buttons, by row
	height int      // of the whole box
}

func (d *Dialog) layout(screenWidth int) dialogLayout {
	var l dialogLayout

	// As wide as the widest part asks for, as far as the screen allows.
	l.inner = text.Width(text.Clean(d.Title))
	for _, line := range d.Text {
		for _, part := range text.Wrap(line, 1<<20) {
			l.inner = max(l.inner, text.Width(part))
		}
	}
	if d.Input != nil {
		// Room for the text and for the cursor behind it.
		l.inner = max(l.inner, inputWidth, d.Input.columns(0, len(d.Input.text))+1)
	}
	all := 0
	for i, b := range d.Buttons {
		if i > 0 {
			all += buttonGap
		}
		all += buttonWidth(b)
	}
	l.inner = max(min(max(l.inner, all), screenWidth-4), 1)

	for _, line := range d.Text {
		l.lines = append(l.lines, text.Wrap(line, l.inner)...)
	}

	used := 0
	for i, b := range d.Buttons {
		w := buttonWidth(b)
		if len(l.rows) > 0 && used+buttonGap+w <= l.inner {
			last := len(l.rows) - 1
			l.rows[last] = append(l.rows[last], i)
			used += buttonGap + w
			continue
		}
		l.rows = append(l.rows, []int{i})
		used = w
	}

	l.height = 2 + len(l.lines)
	if d.Input != nil {
		l.height++
	}
	if len(l.rows) > 0 {
		l.height += 1 + len(l.rows)
	}
	return l
}

// Draw implements Layer.
func (d *Dialog) Draw(c tty.Canvas, th *theme.Theme) {
	box := th.Dialog
	if d.Alert {
		box = th.Alert
	}
	sw, sh := c.Size()
	l := d.layout(sw)
	area := centred(sw, sh, l.inner+4, l.height)
	drawBox(c, area, th.DialogBorder, box, d.Title)

	x, y := area.X+2, area.Y+1
	for _, line := range l.lines {
		c.Text(x, y, line, box.Text)
		y++
	}
	if d.Input != nil {
		d.Input.Draw(c, x, y, l.inner, box.Input, box.InputFresh, d.focus == onInput)
		y++
	}
	y++ // a blank line above the buttons
	for _, row := range l.rows {
		width := (len(row) - 1) * buttonGap
		for _, i := range row {
			width += buttonWidth(d.Buttons[i])
		}
		bx := x + max((l.inner-width)/2, 0)
		for _, i := range row {
			bx = d.drawButton(c, bx, y, i, box) + buttonGap
		}
		y++
	}
}

// keyIndex returns where in a label the letter that picks the button stands,
// or -1 if the label does not have it. A letter that starts a word is
// preferred, because that is where a reader looks for it.
func keyIndex(label string, key rune) int {
	if key == 0 {
		return -1
	}
	first, startsWord := -1, true
	for i, r := range label {
		if unicode.ToLower(r) == unicode.ToLower(key) {
			if startsWord {
				return i
			}
			if first < 0 {
				first = i
			}
		}
		startsWord = r == ' '
	}
	return first
}

// drawButton draws button i at x, y and returns the column behind it.
func (d *Dialog) drawButton(c tty.Canvas, x, y, i int, box theme.Box) int {
	b := d.Buttons[i]
	st := box.Button
	if d.focus == i {
		st = box.ButtonFocus
	}
	label := text.Clean(b.Label)

	x = c.Text(x, y, "[ ", st)
	if at := keyIndex(label, b.Key); at >= 0 && d.focus != i {
		_, size := utf8.DecodeRuneInString(label[at:])
		x = c.Text(x, y, label[:at], st)
		x = c.Text(x, y, label[at:at+size], box.ButtonKey)
		x = c.Text(x, y, label[at+size:], st)
	} else {
		x = c.Text(x, y, label, st)
	}
	return c.Text(x, y, " ]", st)
}

// centred returns a rectangle of the given size in the middle of a screen.
// A rectangle that is too big starts at the top left corner.
func centred(screenWidth, screenHeight, width, height int) tty.Rect {
	return tty.Rect{
		X: max((screenWidth-width)/2, 0),
		Y: max((screenHeight-height)/2, 0),
		W: width,
		H: height,
	}
}

// drawBox clears a rectangle and draws a frame with a title around it.
func drawBox(c tty.Canvas, area tty.Rect, border tty.Border, box theme.Box, title string) {
	c.Fill(area, ' ', box.Text)
	c.Box(area, border, box.Frame)
	if title = text.Truncate(title, area.W-4); title != "" {
		c.Text(area.X+1, area.Y, " ", box.Frame)
		end := c.Text(area.X+2, area.Y, title, box.Title)
		c.Text(end, area.Y, " ", box.Frame)
	}
}

// Prompt asks for a line of text. action is the label of the button that
// accepts it. ok is false if the user cancelled.
func Prompt(d *Display, title, label, initial, action string) (value string, ok bool) {
	dlg := &Dialog{
		Title:   title,
		Text:    []string{label},
		Input:   NewInput(initial),
		Buttons: []Button{{Label: action}, {Label: "Cancel"}},
	}
	if dlg.Run(d) != 0 {
		return "", false
	}
	return dlg.Input.Text(), true
}

// Message shows a text until the user closes it. With alert set it is drawn
// as a report of a problem.
func Message(d *Display, alert bool, title string, lines ...string) {
	dlg := &Dialog{Title: title, Text: lines, Alert: alert, Buttons: []Button{{Label: "OK"}}}
	dlg.Run(d)
}

// Confirm asks whether to go ahead. action is the label of the button that
// says yes; its first letter picks it, and C picks Cancel.
func Confirm(d *Display, title string, lines []string, action string) bool {
	yes, _ := utf8.DecodeRuneInString(action)
	cancel := 'c'
	if unicode.ToLower(yes) == cancel {
		cancel = 0
	}
	dlg := &Dialog{
		Title:   title,
		Text:    lines,
		Buttons: []Button{{Label: action, Key: yes}, {Label: "Cancel", Key: cancel}},
	}
	return dlg.Run(d) == 0
}
