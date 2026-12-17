// Part of go-commander.
// SPDX-License-Identifier: GPL-3.0-or-later

package tty

import "github.com/disfinder/go-commander/internal/text"

// gridCell is one character cell.
type gridCell struct {
	s     string // the cluster; "" for the right half of a wide cluster
	style Style
}

var blankCell = gridCell{s: " "}

// cellGrid is a rectangle of character cells with the overwrite rules of a
// terminal: a wide cluster owns two cells, and writing over either half
// destroys the other. Every Screen implementation keeps one, so that GetCell
// answers the same way on all of them.
type cellGrid struct {
	cols, lines int
	cells       []gridCell
}

func newCellGrid(cols, lines int) cellGrid {
	g := cellGrid{cols: cols, lines: lines, cells: make([]gridCell, cols*lines)}
	for i := range g.cells {
		g.cells[i] = blankCell
	}
	return g
}

// resize changes the size, keeping the cells that exist in both sizes.
func (g *cellGrid) resize(cols, lines int) {
	n := newCellGrid(cols, lines)
	for y := 0; y < min(lines, g.lines); y++ {
		copy(n.cells[y*cols:y*cols+min(cols, g.cols)], g.cells[y*g.cols:])
	}
	*g = n
}

func (g *cellGrid) inside(x, y int) bool {
	return x >= 0 && y >= 0 && x < g.cols && y < g.lines
}

// set stores a cluster. It reports false, and stores nothing, when the cell is
// outside the grid or the cluster does not fit.
func (g *cellGrid) set(x, y int, cluster string, style Style) bool {
	if !g.inside(x, y) || cluster == "" {
		return false
	}
	width := text.Width(cluster)
	if width < 1 {
		width = 1
	}
	if x+width > g.cols {
		return false // a wide cluster does not fit in the last column
	}

	row := g.cells[y*g.cols : (y+1)*g.cols]
	// Overwriting either half of a wide cluster destroys the other half.
	if row[x].s == "" && x > 0 {
		row[x-1].s = " "
	}
	for i := x + 1; i <= x+width && i < g.cols; i++ {
		if row[i].s != "" {
			break
		}
		row[i].s = " "
	}

	row[x] = gridCell{s: cluster, style: style}
	for i := x + 1; i < x+width; i++ {
		row[i] = gridCell{s: "", style: style}
	}
	return true
}

// get returns a cell, or the zero cell outside the grid.
func (g *cellGrid) get(x, y int) gridCell {
	if !g.inside(x, y) {
		return gridCell{}
	}
	return g.cells[y*g.cols+x]
}
