// Part of go-commander.
// SPDX-License-Identifier: GPL-3.0-or-later

// Package theme holds the look of the user interface: the style of every kind
// of text and the characters that frames are drawn with.
package theme

import (
	"github.com/disfinder/go-commander/internal/text"
	"github.com/disfinder/go-commander/internal/tty"
)

// Kind is what a row of a file panel stands for, as far as colour goes.
type Kind int

// Kinds of rows.
const (
	File       Kind = iota // a regular file, and anything not listed below
	Dir                    // a directory
	Link                   // a symbolic link
	BrokenLink             // a symbolic link that leads nowhere
	Exec                   // a file that can be run
	Special                // a device, a pipe or a socket
	numKinds
)

// Bar is how a highlighted row is drawn.
type Bar struct {
	Style tty.Style
	// KeepFg keeps the row's own foreground colour, so that the kind of a
	// file can still be seen under the bar. Style then only gives extra
	// attributes and, unless it is the default colour, the background.
	KeepFg bool
}

// Box is the look of a dialog.
type Box struct {
	Text        tty.Style
	Frame       tty.Style
	Title       tty.Style
	Button      tty.Style
	ButtonFocus tty.Style
	ButtonKey   tty.Style // the letter that picks a button
	Input       tty.Style
	InputFresh  tty.Style // text that the next key typed will replace
	Gauge       tty.Style
}

// Theme is a complete look.
type Theme struct {
	Name string

	// The file panels.
	Text        tty.Style // ordinary text, and the background of the screen
	Header      tty.Style // column headings
	Frame       tty.Style
	FrameActive tty.Style // the frame of the panel that has the focus
	Title       tty.Style
	TitleActive tty.Style
	Kinds       [numKinds]tty.Style
	Marked      tty.Style

	Cursor         Bar // the row under the cursor
	CursorMarked   Bar // the same when that row is marked
	CursorInactive Bar // the cursor of the panel without focus

	// The two lines below the panels.
	Status    tty.Style
	HintKey   tty.Style
	HintLabel tty.Style

	Dialog Box
	Alert  Box // a dialog that reports a problem

	Border       tty.Border // panels
	DialogBorder tty.Border
	GaugeDone    rune
	GaugeRest    rune
}

// Default returns the built-in theme. It paints on the terminal's own
// background with the terminal's own sixteen colours, so it follows whatever
// colour scheme the user has chosen there, light or dark.
func Default() *Theme {
	const bold, dim, reverse, underline = tty.AttrBold, tty.AttrDim, tty.AttrReverse, tty.AttrUnderline
	var (
		red     = tty.Palette(1)
		green   = tty.Palette(2)
		yellow  = tty.Palette(3)
		magenta = tty.Palette(5)
		cyan    = tty.Palette(6)
		blue    = tty.Palette(12) // the bright one: plain blue is hard to read on black
		accent  = cyan
	)

	dialog := Box{
		Frame:       tty.Style{Attrs: bold},
		Title:       tty.Style{Attrs: bold},
		ButtonFocus: tty.Style{Attrs: reverse | bold},
		ButtonKey:   tty.Style{Fg: accent, Attrs: underline},
		Input:       tty.Style{Attrs: underline},
		InputFresh:  tty.Style{Attrs: reverse},
		Gauge:       tty.Style{Fg: accent},
	}
	alert := dialog
	alert.Frame = tty.Style{Fg: red, Attrs: bold}
	alert.Title = tty.Style{Fg: red, Attrs: bold}
	alert.Gauge = tty.Style{Fg: red}

	t := &Theme{
		Name:        "default",
		Header:      tty.Style{Attrs: dim},
		Frame:       tty.Style{Attrs: dim},
		FrameActive: tty.Style{Fg: accent},
		TitleActive: tty.Style{Fg: accent, Attrs: bold},
		Marked:      tty.Style{Fg: yellow, Attrs: bold},

		// Reverse video works on any background, and the colour of the bar
		// still tells the kind of the file.
		Cursor:         Bar{Style: tty.Style{Attrs: reverse}, KeepFg: true},
		CursorMarked:   Bar{Style: tty.Style{Attrs: reverse}, KeepFg: true},
		CursorInactive: Bar{Style: tty.Style{Attrs: reverse | dim}, KeepFg: true},

		HintKey: tty.Style{Fg: accent, Attrs: bold},

		Dialog: dialog,
		Alert:  alert,

		Border:       tty.BorderRound,
		DialogBorder: tty.BorderRound,
		GaugeDone:    0x2588, // full block
		GaugeRest:    0x2591, // light shade
	}
	t.Kinds[Dir] = tty.Style{Fg: blue, Attrs: bold}
	t.Kinds[Link] = tty.Style{Fg: cyan}
	t.Kinds[BrokenLink] = tty.Style{Fg: red}
	t.Kinds[Exec] = tty.Style{Fg: green}
	t.Kinds[Special] = tty.Style{Fg: magenta}
	return t.fit()
}

// fit makes the theme drawable on the terminal as it is set up. Frames and
// gauges are drawn a column at a time, so their characters must be one
// column wide. On a terminal set up for East Asian text the usual line and
// block characters are two wide; plain characters take their place there.
func (t *Theme) fit() *Theme {
	narrow := func(runes ...rune) bool {
		for _, r := range runes {
			if text.Width(string(r)) != 1 {
				return false
			}
		}
		return true
	}
	for _, b := range []*tty.Border{&t.Border, &t.DialogBorder} {
		if !narrow(b.Horizontal, b.Vertical, b.TopLeft, b.TopRight, b.BottomLeft, b.BottomRight,
			b.TeeLeft, b.TeeRight, b.TeeTop, b.TeeBottom, b.Cross) {
			*b = tty.BorderASCII
		}
	}
	if !narrow(t.GaugeDone, t.GaugeRest) {
		t.GaugeDone, t.GaugeRest = '#', '-'
	}
	return t
}

// RowStyle returns the style of a row of a file panel: a row of the given
// kind, marked or not, under the cursor or not, in the panel that has the
// focus (active) or in the other one.
func (t *Theme) RowStyle(kind Kind, marked, cursor, active bool) tty.Style {
	if kind < 0 || kind >= numKinds {
		kind = File
	}
	st := t.Kinds[kind]
	if marked {
		st = t.Marked
	}
	if !cursor {
		return st
	}

	bar := t.CursorInactive
	switch {
	case active && marked:
		bar = t.CursorMarked
	case active:
		bar = t.Cursor
	}
	if !bar.KeepFg {
		return bar.Style
	}
	if !bar.Style.Bg.IsDefault() {
		st.Bg = bar.Style.Bg
	}
	st.Attrs |= bar.Style.Attrs
	return st
}
