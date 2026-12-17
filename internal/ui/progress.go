// Part of go-commander.
// SPDX-License-Identifier: GPL-3.0-or-later

package ui

import (
	"fmt"

	"github.com/disfinder/go-commander/internal/text"
	"github.com/disfinder/go-commander/internal/theme"
	"github.com/disfinder/go-commander/internal/tty"
)

// Progress is a box that shows how long-running work is getting on. It is a
// layer: the work pushes it on the display, changes its fields as it goes,
// and draws the display again.
type Progress struct {
	Title string
	Lines []string // what is being worked on; a long line is cut in its middle
	// Done of Total is how far the current piece has got. A Total of zero
	// means there is nothing to measure, and no gauge is drawn.
	Done, Total int64
	Note        string // shown bottom left, for example a count
	Hint        string // shown bottom right, for example how to stop
}

const progressWidth = 56 // the width of the text area the box asks for

// Draw implements Layer.
func (p *Progress) Draw(c tty.Canvas, th *theme.Theme) {
	box := th.Dialog
	sw, sh := c.Size()
	inner := max(min(progressWidth, sw-4), 1)

	const percentWidth = len(" 100%")
	gauge := p.Total > 0 && inner > percentWidth
	footer := p.Note != "" || p.Hint != ""
	height := 2 + len(p.Lines)
	if gauge {
		height++
	}
	if footer {
		height++
	}

	area := centred(sw, sh, inner+4, height)
	drawBox(c, area, th.DialogBorder, box, p.Title)
	x, y := area.X+2, area.Y+1
	for _, line := range p.Lines {
		c.Text(x, y, text.TruncateMiddle(line, inner), box.Text)
		y++
	}

	if gauge {
		// Not a fraction of an integer product: sizes go up to 2^63.
		part := min(max(float64(p.Done)/float64(p.Total), 0), 1)
		cells := inner - percentWidth
		filled := int(part * float64(cells))
		c.HLine(x, y, filled, th.GaugeDone, box.Gauge)
		c.HLine(x+filled, y, cells-filled, th.GaugeRest, box.Gauge)
		c.Text(x+cells, y, fmt.Sprintf(" %3d%%", int(part*100)), box.Text)
		y++
	}

	if footer {
		hint := text.Truncate(p.Hint, inner)
		hintWidth := text.Width(hint)
		c.Text(x, y, text.Truncate(p.Note, inner-hintWidth-1), box.Text)
		c.Text(x+inner-hintWidth, y, hint, box.Text)
	}
}
