// Part of go-commander.
// SPDX-License-Identifier: GPL-3.0-or-later

// Package ui is the small toolkit the screens of go-commander are built from:
// a display that stacks layers, dialogs, an input field and a progress box.
//
// Everything runs on one goroutine. A dialog is modal: its Run method takes
// over the keyboard until the dialog closes, and draws the dialog on top of
// whatever the display already shows.
package ui

import (
	"github.com/disfinder/go-commander/internal/theme"
	"github.com/disfinder/go-commander/internal/tty"
)

// Layer is a part of the user interface that paints itself. It is handed a
// canvas that covers the whole screen and decides itself where on it to draw.
type Layer interface {
	Draw(c tty.Canvas, th *theme.Theme)
}

// Display paints a stack of layers on a screen: the file panels at the
// bottom, and dialogs above them, one on top of the other.
type Display struct {
	Screen tty.Screen
	Theme  *theme.Theme
	layers []Layer
}

// NewDisplay returns a display without layers.
func NewDisplay(scr tty.Screen, th *theme.Theme) *Display {
	return &Display{Screen: scr, Theme: th}
}

// Push puts a layer on top of the others.
func (d *Display) Push(l Layer) { d.layers = append(d.layers, l) }

// Pop removes the top layer.
func (d *Display) Pop() {
	if n := len(d.layers); n > 0 {
		d.layers[n-1] = nil
		d.layers = d.layers[:n-1]
	}
}

// Draw paints all layers, bottom to top, and sends the result to the
// terminal. The text cursor is hidden unless a layer shows it.
func (d *Display) Draw() {
	c := tty.NewCanvas(d.Screen)
	w, h := c.Size()
	c.Fill(tty.Rect{W: w, H: h}, ' ', d.Theme.Text)
	d.Screen.HideCursor()
	for _, l := range d.layers {
		l.Draw(c, d.Theme)
	}
	d.Screen.Show()
}

// ReadKey draws the display and waits for the next key. A change of the
// terminal size in between only makes it draw again. ok is false when the
// terminal is gone.
func (d *Display) ReadKey() (k tty.Key, ok bool) {
	for {
		d.Draw()
		switch ev := d.Screen.PollEvent(true).(type) {
		case nil:
			return tty.Key{}, false
		case tty.EventKey:
			return ev.Key, true
		}
	}
}

// PendingKey returns a key that was pressed while the program was busy, and
// ok false if there is none. It does not wait. It is how long-running work
// looks for a request to stop.
func (d *Display) PendingKey() (k tty.Key, ok bool) {
	for {
		switch ev := d.Screen.PollEvent(false).(type) {
		case nil:
			return tty.Key{}, false
		case tty.EventKey:
			return ev.Key, true
		case tty.EventResize:
			d.Draw()
		}
	}
}
