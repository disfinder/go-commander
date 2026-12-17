// Part of go-commander.
// SPDX-License-Identifier: GPL-3.0-or-later

package tty

import (
	"strings"
	"testing"
)

// drawn flushes the screen and returns its text.
func drawn(m *MemScreen) string {
	m.Show()
	return m.Text()
}

func lines(s ...string) string { return strings.Join(s, "\n") }

func TestRect(t *testing.T) {
	r := Rect{X: 2, Y: 3, W: 10, H: 4}
	if r.Empty() || !(Rect{W: 0, H: 5}).Empty() || !(Rect{W: 5, H: -1}).Empty() {
		t.Errorf("Empty is wrong")
	}
	if !r.Contains(2, 3) || !r.Contains(11, 6) || r.Contains(12, 3) || r.Contains(2, 7) || r.Contains(1, 3) {
		t.Errorf("Contains is wrong")
	}
	if got := r.Inset(1, 1); got != (Rect{X: 3, Y: 4, W: 8, H: 2}) {
		t.Errorf("Inset = %+v", got)
	}
	if got := r.Inset(9, 0); !got.Empty() {
		t.Errorf("an inset larger than the rectangle must be empty, got %+v", got)
	}
	if got := r.Intersect(Rect{X: 8, Y: 0, W: 10, H: 5}); got != (Rect{X: 8, Y: 3, W: 4, H: 2}) {
		t.Errorf("Intersect = %+v", got)
	}
	if got := r.Intersect(Rect{X: 20, Y: 20, W: 3, H: 3}); !got.Empty() {
		t.Errorf("disjoint rectangles must intersect in nothing, got %+v", got)
	}
}

func TestCanvasText(t *testing.T) {
	m := NewMemScreen(12, 3)
	c := NewCanvas(m)
	if w, h := c.Size(); w != 12 || h != 3 {
		t.Fatalf("Size = %d, %d", w, h)
	}

	st := Style{Fg: Palette(3), Attrs: AttrBold}
	if end := c.Text(2, 1, "ab世c", st); end != 7 {
		t.Errorf("Text returned %d, want the column after the text, 7", end)
	}
	if got := drawn(m); got != lines("", "  ab世c", "") {
		t.Errorf("screen:\n%s", got)
	}
	if m.StyleAt(2, 1) != st || m.StyleAt(0, 0) != (Style{}) {
		t.Errorf("styles are wrong")
	}
}

func TestCanvasTextIsClipped(t *testing.T) {
	m := NewMemScreen(6, 2)
	c := NewCanvas(m)

	if end := c.Text(4, 0, "abcdef", Style{}); end != 10 {
		t.Errorf("the returned column ignores clipping, got %d", end)
	}
	c.Text(-2, 1, "xyZ", Style{})
	c.Text(0, 5, "below", Style{})
	c.Text(0, -1, "above", Style{})
	if got := drawn(m); got != lines("    ab", "Z") {
		t.Errorf("screen:\n%s", got)
	}

	// A wide cluster that would stick out is not drawn at all.
	m2 := NewMemScreen(4, 1)
	NewCanvas(m2).Text(1, 0, "a世界", Style{})
	if got := drawn(m2); got != " a世" {
		t.Errorf("wide clusters at the edge: %q", got)
	}
	m3 := NewMemScreen(4, 1)
	NewCanvas(m3).Text(0, 0, "ab世界", Style{}) // the second wide cluster does not fit
	if got := drawn(m3); got != "ab世" {
		t.Errorf("wide clusters at the edge: %q", got)
	}
}

func TestCanvasTextIsCleaned(t *testing.T) {
	m := NewMemScreen(10, 1)
	NewCanvas(m).Text(0, 0, "a\tb\nc", Style{})
	if got := drawn(m); got != "a?b?c" {
		t.Errorf("control characters must not reach the terminal: %q", got)
	}
}

func TestCanvasSub(t *testing.T) {
	m := NewMemScreen(10, 4)
	c := NewCanvas(m)
	inner := c.Sub(Rect{X: 2, Y: 1, W: 5, H: 2})
	if w, h := inner.Size(); w != 5 || h != 2 {
		t.Fatalf("Size of the part = %d, %d", w, h)
	}

	inner.Text(0, 0, "abcdefgh", Style{}) // cut at the part's right edge
	inner.Text(-1, 1, "xyz", Style{})     // cut at its left edge
	inner.Text(0, 2, "outside", Style{})  // below it
	if got := drawn(m); got != lines("", "  abcde", "  yz", "") {
		t.Errorf("screen:\n%s", got)
	}

	// A part of a part: positions add up, and it cannot grow past its parent.
	nested := inner.Sub(Rect{X: 3, Y: 0, W: 10, H: 10})
	if w, h := nested.Size(); w != 2 || h != 2 {
		t.Errorf("a part is limited to its parent, Size = %d, %d", w, h)
	}
	nested.Text(0, 1, "QRS", Style{})
	if got := drawn(m); got != lines("", "  abcde", "  yz QR", "") {
		t.Errorf("screen:\n%s", got)
	}

	// A part that lies outside draws nothing.
	gone := c.Sub(Rect{X: 20, Y: 20, W: 5, H: 5})
	gone.Text(0, 0, "x", Style{})
	if w, h := gone.Size(); w != 0 || h != 0 {
		t.Errorf("Size of a part outside = %d, %d", w, h)
	}
}

func TestCanvasFillAndLines(t *testing.T) {
	m := NewMemScreen(8, 4)
	c := NewCanvas(m)
	c.Fill(Rect{X: 1, Y: 0, W: 3, H: 2}, '#', Style{})
	c.Fill(Rect{X: 6, Y: 3, W: 9, H: 9}, '+', Style{}) // cut at the corner
	c.HLine(0, 2, 5, '=', Style{})
	c.VLine(7, 0, 3, '!', Style{})
	c.HLine(-2, 3, 4, '~', Style{}) // two cells remain
	if got := drawn(m); got != lines(" ###   !", " ###   !", "=====  !", "~~    ++") {
		t.Errorf("screen:\n%s", got)
	}
}

func TestCanvasBox(t *testing.T) {
	m := NewMemScreen(8, 5)
	c := NewCanvas(m)
	c.Box(Rect{X: 1, Y: 1, W: 5, H: 3}, BorderLight, Style{})
	if got := drawn(m); got != lines("", " ┌───┐", " │   │", " └───┘", "") {
		t.Errorf("light box:\n%s", got)
	}

	c.Box(Rect{X: 0, Y: 0, W: 8, H: 5}, BorderRound, Style{})
	if got := drawn(m); got != lines("╭──────╮", "│┌───┐ │", "││   │ │", "│└───┘ │", "╰──────╯") {
		t.Errorf("round box:\n%s", got)
	}

	m2 := NewMemScreen(4, 3)
	c2 := NewCanvas(m2)
	c2.Box(Rect{W: 4, H: 3}, BorderDouble, Style{})
	if got := drawn(m2); got != lines("╔══╗", "║  ║", "╚══╝") {
		t.Errorf("double box:\n%s", got)
	}
	c2.Box(Rect{W: 4, H: 3}, BorderASCII, Style{})
	if got := drawn(m2); got != lines("+--+", "|  |", "+--+") {
		t.Errorf("ASCII box:\n%s", got)
	}

	// Too small to have an inside: nothing is drawn.
	m3 := NewMemScreen(4, 3)
	c3 := NewCanvas(m3)
	c3.Box(Rect{W: 1, H: 3}, BorderLight, Style{})
	c3.Box(Rect{W: 4, H: 1}, BorderLight, Style{})
	c3.Box(Rect{W: 0, H: 0}, BorderLight, Style{})
	if got := drawn(m3); got != lines("", "", "") {
		t.Errorf("degenerate boxes drew:\n%s", got)
	}
}

func TestCanvasRecolor(t *testing.T) {
	m := NewMemScreen(6, 2)
	c := NewCanvas(m)
	c.Text(0, 0, "ab世cd", Style{})
	c.Text(0, 1, "xyz", Style{})
	dim := Style{Fg: Palette(8)}
	c.Recolor(Rect{X: 1, Y: 0, W: 3, H: 5}, dim)

	if got := drawn(m); got != lines("ab世cd", "xyz") {
		t.Errorf("Recolor must keep the text:\n%s", got)
	}
	want := []string{".DDD..", ".DDD.."}
	for y, row := range want {
		for x, ch := range row {
			if got := m.StyleAt(x, y) == dim; got != (ch == 'D') {
				t.Errorf("cell %d,%d: recoloured = %v, want %v", x, y, got, ch == 'D')
			}
		}
	}
}

func TestCanvasSetCursor(t *testing.T) {
	m := NewMemScreen(10, 4)
	inner := NewCanvas(m).Sub(Rect{X: 2, Y: 1, W: 5, H: 2})
	inner.SetCursor(3, 1)
	if x, y, on := m.Cursor(); x != 5 || y != 2 || !on {
		t.Errorf("Cursor = %d, %d, %v", x, y, on)
	}
	inner.SetCursor(9, 0) // outside the part: hidden
	if _, _, on := m.Cursor(); on {
		t.Errorf("a cursor outside the canvas must be hidden")
	}
}
