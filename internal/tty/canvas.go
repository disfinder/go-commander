// Part of go-commander.
// SPDX-License-Identifier: GPL-3.0-or-later

package tty

import "github.com/disfinder/go-commander/internal/text"

// Rect is a rectangle of cells: its top-left corner and its size.
type Rect struct {
	X, Y, W, H int
}

// Empty reports whether the rectangle holds no cell.
func (r Rect) Empty() bool { return r.W <= 0 || r.H <= 0 }

// Contains reports whether the cell at x, y lies in the rectangle.
func (r Rect) Contains(x, y int) bool {
	return x >= r.X && y >= r.Y && x < r.X+r.W && y < r.Y+r.H
}

// Inset returns the rectangle made smaller by dx cells on the left and on the
// right and by dy cells at the top and at the bottom.
func (r Rect) Inset(dx, dy int) Rect {
	return Rect{X: r.X + dx, Y: r.Y + dy, W: r.W - 2*dx, H: r.H - 2*dy}
}

// Intersect returns the cells that lie in both rectangles.
func (r Rect) Intersect(o Rect) Rect {
	x0, y0 := max(r.X, o.X), max(r.Y, o.Y)
	x1, y1 := min(r.X+r.W, o.X+o.W), min(r.Y+r.H, o.Y+o.H)
	if x1 <= x0 || y1 <= y0 {
		return Rect{}
	}
	return Rect{X: x0, Y: y0, W: x1 - x0, H: y1 - y0}
}

// Border is the set of characters a frame is drawn with.
type Border struct {
	Horizontal, Vertical    rune
	TopLeft, TopRight       rune
	BottomLeft, BottomRight rune
	TeeLeft, TeeRight       rune // where a horizontal line meets the left or right side
	TeeTop, TeeBottom       rune // where a vertical line meets the top or bottom side
	Cross                   rune
}

// Ready-made borders.
var (
	BorderLight  = Border{'─', '│', '┌', '┐', '└', '┘', '├', '┤', '┬', '┴', '┼'}
	BorderRound  = Border{'─', '│', '╭', '╮', '╰', '╯', '├', '┤', '┬', '┴', '┼'}
	BorderDouble = Border{'═', '║', '╔', '╗', '╚', '╝', '╠', '╣', '╦', '╩', '╬'}
	BorderASCII  = Border{'-', '|', '+', '+', '+', '+', '+', '+', '+', '+', '+'}
)

// Canvas draws on a rectangular part of a Screen. Positions are relative to
// the top-left corner of that part, and nothing is ever drawn outside it, so a
// piece of the interface that is handed a Canvas cannot scribble over its
// neighbours.
//
// A Canvas is a small value; copy it freely.
type Canvas struct {
	scr    Screen
	origin Rect // X, Y: where position 0, 0 is on the screen
	clip   Rect // the cells that may be drawn, in screen positions
}

// NewCanvas returns a canvas that covers the whole screen.
func NewCanvas(s Screen) Canvas {
	cols, lines := s.Size()
	whole := Rect{W: cols, H: lines}
	return Canvas{scr: s, origin: whole, clip: whole}
}

// Sub returns a canvas for a part of this one. r is given in this canvas's
// positions. The part cannot reach beyond its parent.
func (c Canvas) Sub(r Rect) Canvas {
	abs := Rect{X: c.origin.X + r.X, Y: c.origin.Y + r.Y, W: r.W, H: r.H}
	return Canvas{scr: c.scr, origin: abs, clip: abs.Intersect(c.clip)}
}

// Size returns the width and height of the area that can be drawn on.
func (c Canvas) Size() (w, h int) { return c.clip.W, c.clip.H }

// put draws one cluster of the given width, if all of it fits.
func (c Canvas) put(x, y int, cluster string, width int, st Style) {
	ax, ay := c.origin.X+x, c.origin.Y+y
	if c.clip.Contains(ax, ay) && ax+width <= c.clip.X+c.clip.W {
		c.scr.SetCell(ax, ay, cluster, st)
	}
}

// Text draws s on one line, starting at x, y, and returns the column after
// its last character. The text is made safe to draw first (see text.Clean).
// A double-width character that would stick out of the canvas is left out.
func (c Canvas) Text(x, y int, s string, st Style) int {
	for rest := text.Clean(s); rest != ""; {
		cluster, width, r := text.NextCluster(rest)
		rest = r
		if width == 0 {
			continue // only characters without width are left
		}
		c.put(x, y, cluster, width, st)
		x += width
	}
	return x
}

// Fill fills a rectangle with one character.
func (c Canvas) Fill(r Rect, ch rune, st Style) {
	for y := r.Y; y < r.Y+r.H; y++ {
		c.HLine(r.X, y, r.W, ch, st)
	}
}

// HLine draws n cells of ch to the right of x, y.
func (c Canvas) HLine(x, y, n int, ch rune, st Style) {
	s := string(ch)
	for i := 0; i < n; i++ {
		c.put(x+i, y, s, 1, st)
	}
}

// VLine draws n cells of ch downwards from x, y.
func (c Canvas) VLine(x, y, n int, ch rune, st Style) {
	s := string(ch)
	for i := 0; i < n; i++ {
		c.put(x, y+i, s, 1, st)
	}
}

// Box draws a frame along the edge of r. A rectangle less than two cells wide
// or high has no room for a frame, and nothing is drawn.
func (c Canvas) Box(r Rect, b Border, st Style) {
	if r.W < 2 || r.H < 2 {
		return
	}
	right, bottom := r.X+r.W-1, r.Y+r.H-1
	c.HLine(r.X+1, r.Y, r.W-2, b.Horizontal, st)
	c.HLine(r.X+1, bottom, r.W-2, b.Horizontal, st)
	c.VLine(r.X, r.Y+1, r.H-2, b.Vertical, st)
	c.VLine(right, r.Y+1, r.H-2, b.Vertical, st)
	c.put(r.X, r.Y, string(b.TopLeft), 1, st)
	c.put(right, r.Y, string(b.TopRight), 1, st)
	c.put(r.X, bottom, string(b.BottomLeft), 1, st)
	c.put(right, bottom, string(b.BottomRight), 1, st)
}

// Recolor gives the cells of a rectangle a new style and keeps their text.
func (c Canvas) Recolor(r Rect, st Style) {
	area := Rect{X: c.origin.X + r.X, Y: c.origin.Y + r.Y, W: r.W, H: r.H}.Intersect(c.clip)
	for y := area.Y; y < area.Y+area.H; y++ {
		for x := area.X; x < area.X+area.W; x++ {
			// The right half of a double-width character reads as "" and is
			// restyled together with its left half.
			if cluster, _ := c.scr.GetCell(x, y); cluster != "" {
				c.scr.SetCell(x, y, cluster, st)
			}
		}
	}
}

// SetCursor shows the text cursor at x, y, or hides it if that position is
// outside the canvas.
func (c Canvas) SetCursor(x, y int) {
	ax, ay := c.origin.X+x, c.origin.Y+y
	if c.clip.Contains(ax, ay) {
		c.scr.ShowCursor(ax, ay)
	} else {
		c.scr.HideCursor()
	}
}
