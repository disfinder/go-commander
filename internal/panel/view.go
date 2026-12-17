// Part of go-commander.
// SPDX-License-Identifier: GPL-3.0-or-later

package panel

import (
	"fmt"
	"path/filepath"
	"strings"

	"github.com/disfinder/go-commander/internal/format"
	"github.com/disfinder/go-commander/internal/text"
	"github.com/disfinder/go-commander/internal/theme"
	"github.com/disfinder/go-commander/internal/tty"
)

// columns are the widths of the columns of a panel. A width of zero means
// that the column is left out.
type columns struct {
	name, size, date int
}

// layout shares out the width inside the frame. The name gets what the other
// columns leave. On a narrow panel the time of day goes first, then the date,
// then the size.
func layout(inner int) columns {
	const (
		gap       = 2  // blanks between two columns
		minName   = 12 // a column is dropped before the name gets narrower
		roomyName = 24 // from here on there is room for the time of day
	)
	base := inner - 2 // less the mark at the left and a blank at the right
	withSize := base - gap - format.SizeWidth
	switch full, short := withSize-gap-format.DateTimeWidth, withSize-gap-format.DateWidth; {
	case full >= roomyName:
		return columns{full, format.SizeWidth, format.DateTimeWidth}
	case short >= minName:
		return columns{short, format.SizeWidth, format.DateWidth}
	case withSize >= minName:
		return columns{withSize, format.SizeWidth, 0}
	}
	return columns{max(base, 0), 0, 0}
}

// line lays out one line of the list. A name that is too long loses its
// middle, so that its start and its ending both stay readable.
func (l columns) line(mark, name, size, date string) string {
	var b strings.Builder
	b.WriteString(mark)
	b.WriteString(text.PadRight(text.TruncateMiddle(name, l.name), l.name))
	if l.size > 0 {
		b.WriteString("  ")
		b.WriteString(text.PadLeft(size, l.size))
	}
	if l.date > 0 {
		b.WriteString("  ")
		b.WriteString(text.PadRight(date, l.date))
	}
	b.WriteString(" ")
	return b.String()
}

// row lays out the line of an entry. A directory is written with a slash
// after its name; only files show a size.
func (l columns) row(e Entry) string {
	mark, name, size := " ", e.Name, ""
	if e.Marked {
		mark = "*"
	}
	if e.Dir {
		name += "/"
	}
	if e.Mode.IsRegular() {
		size = format.Size(e.Size)
	}
	date := format.Date(e.ModTime)
	if l.date == format.DateTimeWidth {
		date = format.DateTime(e.ModTime)
	}
	return l.line(mark, name, size, date)
}

// Tilde returns a path in its short form: with "~" in place of the home
// directory, if the path is the home directory or lies below it.
func Tilde(path, home string) string {
	sep := string(filepath.Separator)
	switch rest, below := strings.CutPrefix(path, home+sep); {
	case home == "":
		return path
	case path == home:
		return "~"
	case below:
		return "~" + sep + rest
	}
	return path
}

// title returns the directory as it is written in the frame.
func (p *Panel) title() string { return Tilde(p.Dir, p.Home) }

// scroll chooses the first row to show when there is room for rows of them:
// the cursor must be in view, and no room may be wasted.
func (p *Panel) scroll(rows int) {
	if rows <= 0 {
		return
	}
	p.top = min(p.top, p.Cursor)
	if p.Cursor >= p.top+rows {
		p.top = p.Cursor - rows + 1
	}
	p.top = max(min(p.top, len(p.Entries)-rows), 0)
}

// Draw paints the panel so that it fills the canvas: a frame with the
// directory in its top line, a line of column headings, the list, and in the
// bottom line a count of what is marked and the position of the cursor.
//
// active says whether this is the panel that has the focus.
func (p *Panel) Draw(c tty.Canvas, th *theme.Theme, active bool) {
	w, h := c.Size()
	frame, titleStyle := th.Frame, th.Title
	if active {
		frame, titleStyle = th.FrameActive, th.TitleActive
	}
	whole := tty.Rect{W: w, H: h}
	c.Fill(whole, ' ', th.Text)
	c.Box(whole, th.Border, frame)

	inner, rows := w-2, h-3
	p.page = max(rows, 0)
	if inner <= 0 || h < 2 {
		return
	}

	if title := text.TruncateLeft(p.title(), inner-2); title != "" {
		c.Text(1, 0, " ", frame)
		end := c.Text(2, 0, title, titleStyle)
		c.Text(end, 0, " ", frame)
	}

	cols := layout(inner)
	body := c.Sub(tty.Rect{X: 1, Y: 1, W: inner, H: h - 2})
	body.Text(0, 0, cols.line(" ", "Name", "Size", "Modified"), th.Header)
	p.scroll(rows)
	for i := 0; i < rows && p.top+i < len(p.Entries); i++ {
		n := p.top + i
		e := p.Entries[n]
		body.Text(0, 1+i, cols.row(e), th.RowStyle(e.Kind(), e.Marked, n == p.Cursor, active))
	}

	p.drawFooter(c.Sub(tty.Rect{X: 1, Y: h - 1, W: inner, H: 1}), th, frame)
}

// drawFooter writes into the bottom line of the frame: at the left what is
// marked, at the right the row the cursor is on and the number of rows.
func (p *Panel) drawFooter(c tty.Canvas, th *theme.Theme, frame tty.Style) {
	width, _ := c.Size()
	used := 0
	if n, size := p.Marked(); n > 0 {
		marked := fmt.Sprintf("%d marked, %s", n, format.Readable(size))
		if marked = text.Truncate(marked, width-2); marked != "" {
			c.Text(0, 0, " ", frame)
			used = c.Text(1, 0, marked, th.Marked)
			used = c.Text(used, 0, " ", frame)
		}
	}
	position := fmt.Sprintf(" %d/%d ", min(p.Cursor+1, len(p.Entries)), len(p.Entries))
	if len(position) <= width-used {
		c.Text(width-len(position), 0, position, frame)
	}
}
