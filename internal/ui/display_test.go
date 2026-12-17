// Part of go-commander.
// SPDX-License-Identifier: GPL-3.0-or-later

package ui

import (
	"testing"

	"github.com/disfinder/go-commander/internal/theme"
	"github.com/disfinder/go-commander/internal/tty"
)

func TestDisplayDrawsLayersBottomUp(t *testing.T) {
	d, scr := newDisplay(8, 2)
	d.Push(dots{})
	d.Push(label("ab"))
	d.Draw()
	if got := scr.Text(); got != "ab......\n........" {
		t.Errorf("screen = %q", got)
	}

	d.Pop()
	d.Draw()
	if got := scr.Text(); got != "........\n........" {
		t.Errorf("after Pop the screen = %q", got)
	}
	if scr.Shows != 2 {
		t.Errorf("each Draw must send the screen to the terminal once; Show ran %d times", scr.Shows)
	}
}

func TestDisplayErasesWhatWasThere(t *testing.T) {
	d, scr := newDisplay(8, 1)
	th := d.Theme
	th.Text = tty.Style{Fg: tty.Palette(3)}
	scr.SetCell(5, 0, "x", tty.Style{})
	d.Push(label("ab"))
	d.Draw()
	if got := scr.Text(); got != "ab" {
		t.Errorf("screen = %q, the old x must be gone", got)
	}
	if got := scr.StyleAt(5, 0); got != th.Text {
		t.Errorf("the background has style %+v, want the theme's text style", got)
	}
}

// cursorAt is a layer that shows the text cursor.
type cursorAt struct{ x, y int }

func (l cursorAt) Draw(c tty.Canvas, th *theme.Theme) { c.SetCursor(l.x, l.y) }

func TestDisplayHidesTheCursorUnlessALayerShowsIt(t *testing.T) {
	d, scr := newDisplay(8, 2)
	scr.ShowCursor(1, 1)
	d.Push(dots{})
	d.Draw()
	if _, _, visible := scr.Cursor(); visible {
		t.Errorf("the cursor must be hidden when no layer asks for it")
	}

	d.Push(cursorAt{3, 1})
	d.Draw()
	if x, y, visible := scr.Cursor(); !visible || x != 3 || y != 1 {
		t.Errorf("cursor = %d,%d visible=%v, want 3,1 visible", x, y, visible)
	}
}

// sizeLabel is a layer that shows the size of the screen.
type sizeLabel struct{}

func (sizeLabel) Draw(c tty.Canvas, th *theme.Theme) {
	w, h := c.Size()
	c.Text(0, 0, string(rune('0'+w))+"x"+string(rune('0'+h)), th.Text)
}

func TestReadKeyRedrawsAndSkipsResizes(t *testing.T) {
	d, scr := newDisplay(8, 2)
	d.Push(sizeLabel{})
	scr.Script().Snap("first").Resize(6, 3).Snap("resized").Key(tty.F(5))

	k, ok := d.ReadKey()
	if !ok || k != tty.F(5) {
		t.Fatalf("ReadKey = %v, %v; want F5", k, ok)
	}
	if got := scr.Snapshot("first"); got != "8x2\n" {
		t.Errorf("the screen must be drawn before the program waits: %q", got)
	}
	if got := scr.Snapshot("resized"); got != "6x3\n\n" {
		t.Errorf("after a resize the screen must be drawn again: %q", got)
	}
}

func TestReadKeyWhenTheTerminalIsGone(t *testing.T) {
	scr := tty.NewMemScreen(8, 2)
	d := NewDisplay(gone{scr}, theme.Default())
	if k, ok := d.ReadKey(); ok {
		t.Errorf("ReadKey = %v, true; want failure", k)
	}
}

func TestPendingKey(t *testing.T) {
	d, scr := newDisplay(8, 2)
	d.Push(sizeLabel{})
	if k, ok := d.PendingKey(); ok {
		t.Errorf("PendingKey with no input = %v, true", k)
	}

	scr.Script().AfterPolls(2, tty.Named(tty.KeyEsc))
	if _, ok := d.PendingKey(); ok {
		t.Errorf("the key came one poll early")
	}
	if k, ok := d.PendingKey(); !ok || k != tty.Named(tty.KeyEsc) {
		t.Errorf("PendingKey = %v, %v; want Esc", k, ok)
	}
	if scr.Shows != 0 {
		t.Errorf("PendingKey must not draw when nothing changed")
	}
}
