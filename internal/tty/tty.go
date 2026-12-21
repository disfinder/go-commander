// Part of go-commander.
// SPDX-License-Identifier: GPL-3.0-or-later

// Package tty is the terminal as the rest of the program sees it: a grid of
// character cells, a text cursor, and a queue of key presses and resizes.
//
// Everything above this package draws through the Screen interface, which has
// three implementations: a real terminal (driven by the tcell library, in a
// build-constrained file), a stub for targets that have no terminal support,
// and MemScreen, a screen that lives in memory and replays scripted input, for
// tests. No other package imports a terminal library.
package tty

import "errors"

// ErrNoTerminal is returned by Open on targets that have no terminal backend.
var ErrNoTerminal = errors.New("no terminal support on this platform")

// Screen is a terminal: a grid of character cells, a cursor and an input
// queue. All methods must be called from one goroutine.
type Screen interface {
	// Size returns the size in columns and lines.
	Size() (cols, lines int)

	// SetCell puts one display cluster at column x, line y. A cluster wider
	// than one cell also occupies the cell to its right. Positions outside
	// the screen are ignored.
	SetCell(x, y int, cluster string, style Style)

	// GetCell returns the cluster and style last put at column x, line y.
	// It returns ("", Style{}) outside the screen, and "" for the right half
	// of a double-width cluster.
	GetCell(x, y int) (cluster string, style Style)

	// ShowCursor places the visible cursor; HideCursor hides it.
	ShowCursor(x, y int)
	HideCursor()

	// Show sends everything drawn since the last Show to the terminal.
	Show()

	// Sync repaints the whole terminal from scratch. It is needed after
	// another program has written to the terminal.
	Sync()

	// PollEvent returns the next input event. With block false it returns
	// nil at once when nothing is pending. With block true it returns nil
	// only when the terminal is gone, and a terminal that is gone stays
	// gone: from then on every call returns nil at once.
	PollEvent(block bool) Event

	// Suspend hands the terminal back (normal screen, line input) so that a
	// child process can use it. Resume takes it back.
	Suspend() error
	Resume() error

	// Fini restores the terminal for good.
	Fini()
}

// Event is an input event: EventKey or EventResize.
type Event interface {
	isEvent()
}

// EventKey is a key press, in normal form (see Normalize).
type EventKey struct {
	Key Key
}

// EventResize reports a new terminal size.
type EventResize struct {
	Cols, Lines int
}

func (EventKey) isEvent()    {}
func (EventResize) isEvent() {}
