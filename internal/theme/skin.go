// Part of go-commander.
// SPDX-License-Identifier: GPL-3.0-or-later

package theme

import (
	"fmt"
	"strings"
	"unicode/utf8"

	"github.com/disfinder/go-commander/internal/keyfile"
	"github.com/disfinder/go-commander/internal/text"
	"github.com/disfinder/go-commander/internal/tty"
)

// FromSkin returns the theme that a skin file of Midnight Commander
// describes, so that people who have such files can go on using them.
//
// The format is the one the manual page of Midnight Commander documents
// under "Skins": a key file whose values are colour pairs written
// "foreground;background;attributes". A part that is left out comes from the
// "_default_" pair of the same group, and that in turn from the one in
// [core]. Colours are the sixteen names, "default", "color0" to "color255",
// "rgb000" to "rgb555", "gray0" to "gray23" and "#rrggbb"; attributes are
// bold, italic, underline, reverse and blink, joined with "+". The [aliases]
// group gives further names to colours and to attributes, and [Lines] holds
// the characters that frames are drawn with.
//
// A skin describes more than go-commander has (menus, a help viewer, an
// editor); what has no counterpart here is ignored. What it does not
// describe keeps the look of the built-in theme.
func FromSkin(data []byte) (*Theme, error) {
	file, err := keyfile.Parse(data)
	if err != nil {
		return nil, fmt.Errorf("skin: %w", err)
	}
	s := &skin{file: file}

	core := s.pair("core", "_default_", tty.Style{})
	section := func(group string) tty.Style { return s.pair(group, "_default_", core) }

	builtin := Default()
	th := &Theme{
		Text:        core,
		Header:      s.pair("core", "header", core),
		Frame:       core,
		FrameActive: core,
		Title:       core,
		// The panel that has the focus is told by its title.
		TitleActive: s.pair("core", "reverse", core),
		Marked:      s.pair("core", "marked", core),

		// The cursor has the skin's colours whatever the file is, and the
		// panel without the focus shows none.
		Cursor:         Bar{Style: s.pair("core", "selected", core)},
		CursorMarked:   Bar{Style: s.pair("core", "markselect", core)},
		CursorInactive: Bar{KeepFg: true},

		Status:    section("statusbar"),
		HintKey:   s.pair("buttonbar", "hotkey", section("buttonbar")),
		HintLabel: s.pair("buttonbar", "button", section("buttonbar")),

		Border:    builtin.Border,
		GaugeDone: builtin.GaugeDone,
		GaugeRest: builtin.GaugeRest,
	}
	th.Name, _ = file.String("skin", "description")

	th.Kinds[File] = core
	th.Kinds[Dir] = s.pair("filehighlight", "directory", core)
	th.Kinds[Link] = s.pair("filehighlight", "symlink", core)
	th.Kinds[BrokenLink] = s.pair("filehighlight", "stalelink", core)
	th.Kinds[Exec] = s.pair("filehighlight", "executable", core)
	th.Kinds[Special] = s.pair("filehighlight", "device", s.pair("filehighlight", "special", core))

	input := s.pair("core", "input", core)
	box := func(group, title, focus, letter string) Box {
		base := section(group)
		return Box{
			Text:        base,
			Frame:       base,
			Title:       s.pair(group, title, base),
			Button:      base,
			ButtonFocus: s.pair(group, focus, base),
			ButtonKey:   s.pair(group, letter, base),
			Input:       input,
			InputFresh:  s.pair("core", "inputunchanged", input),
			Gauge:       s.pair("core", "gauge", core),
		}
	}
	th.Dialog = box("dialog", "dtitle", "dfocus", "dhotnormal")
	th.Alert = box("error", "errdtitle", "errdfocus", "errdhotnormal")

	// Panels are drawn with the single lines of the skin and dialogs with
	// its double lines, where it has them.
	b := &th.Border
	s.line(&b.Horizontal, "horiz")
	s.line(&b.Vertical, "vert")
	s.line(&b.TopLeft, "lefttop")
	s.line(&b.TopRight, "righttop")
	s.line(&b.BottomLeft, "leftbottom")
	s.line(&b.BottomRight, "rightbottom")
	s.line(&b.TeeLeft, "leftmiddle")
	s.line(&b.TeeRight, "rightmiddle")
	s.line(&b.TeeTop, "topmiddle", "centertop")
	s.line(&b.TeeBottom, "bottommiddle", "centerbottom")
	s.line(&b.Cross, "cross", "centermiddle")

	th.DialogBorder = th.Border
	d := &th.DialogBorder
	s.line(&d.Horizontal, "dhoriz")
	s.line(&d.Vertical, "dvert")
	s.line(&d.TopLeft, "dlefttop")
	s.line(&d.TopRight, "drighttop")
	s.line(&d.BottomLeft, "dleftbottom")
	s.line(&d.BottomRight, "drightbottom")
	s.line(&d.TeeLeft, "dleftmiddle")
	s.line(&d.TeeRight, "drightmiddle")
	s.line(&d.TeeTop, "dtopmiddle")
	s.line(&d.TeeBottom, "dbottommiddle")

	if s.err != nil {
		return nil, s.err
	}
	return th.fit(), nil
}

// skin reads values from a skin file and remembers the first thing that was
// wrong with one.
type skin struct {
	file *keyfile.File
	err  error
}

func (s *skin) fail(group, key, format string, args ...any) {
	if s.err == nil {
		s.err = fmt.Errorf("skin: [%s] %s: %s", group, key, fmt.Sprintf(format, args...))
	}
}

// alias follows a name through the [aliases] group to what it stands for.
func (s *skin) alias(group, key, word string) string {
	for hops := 0; ; hops++ {
		meaning, ok := s.file.String("aliases", word)
		if !ok {
			return word
		}
		if hops > len(s.file.Keys("aliases")) {
			s.fail(group, key, "the alias %q leads back to itself", word)
			return ""
		}
		word = strings.TrimSpace(meaning)
	}
}

// pair returns the style that a colour pair in the file describes. The parts
// the pair leaves out, and all of it if the key is missing, come from base.
func (s *skin) pair(group, key string, base tty.Style) tty.Style {
	parts, ok := s.file.List(group, key)
	if !ok {
		return base
	}
	if len(parts) > 3 {
		s.fail(group, key, "a colour pair has a foreground, a background and attributes, and nothing more")
		return base
	}
	st := base
	for i, part := range parts {
		if part = s.alias(group, key, part); part == "" {
			continue
		}
		switch i {
		case 0, 1:
			colour, ok := parseColour(part)
			if !ok {
				s.fail(group, key, "unknown colour %q", part)
			}
			if i == 0 {
				st.Fg = colour
			} else {
				st.Bg = colour
			}
		case 2:
			st.Attrs = 0
			for _, word := range strings.Split(part, "+") {
				word = s.alias(group, key, strings.TrimSpace(word))
				for _, name := range strings.Split(word, "+") {
					attr, ok := attributes[strings.ToLower(strings.TrimSpace(name))]
					if !ok {
						s.fail(group, key, "unknown attribute %q", name)
					}
					st.Attrs |= attr
				}
			}
		}
	}
	return st
}

// line sets a line character from the first of the given keys that holds
// exactly one character of normal width.
func (s *skin) line(target *rune, keys ...string) {
	for _, group := range []string{"Lines", "lines"} {
		for _, key := range keys {
			value, _ := s.file.String(group, key)
			value = strings.TrimSpace(value)
			if r, size := utf8.DecodeRuneInString(value); size > 0 && size == len(value) && text.Width(value) == 1 {
				*target = r
				return
			}
		}
	}
}

var attributes = map[string]tty.Attr{
	"none":      0,
	"bold":      tty.AttrBold,
	"italic":    tty.AttrItalic,
	"underline": tty.AttrUnderline,
	"reverse":   tty.AttrReverse,
	"blink":     tty.AttrBlink,
}

// colourNames are the sixteen colours of a terminal by the names the manual
// page gives them. Note "brown" for the dark yellow and "gray" for the
// bright black.
var colourNames = map[string]int{
	"black": 0, "red": 1, "green": 2, "brown": 3, "blue": 4, "magenta": 5, "cyan": 6, "lightgray": 7,
	"gray": 8, "brightred": 9, "brightgreen": 10, "yellow": 11, "brightblue": 12, "brightmagenta": 13,
	"brightcyan": 14, "white": 15,
}

// digits returns the value of a string of decimal digits with at most three
// of them, and ok false for anything else.
func digits(s string) (n int, ok bool) {
	if s == "" || len(s) > 3 {
		return 0, false
	}
	for _, c := range []byte(s) {
		if c < '0' || c > '9' {
			return 0, false
		}
		n = n*10 + int(c-'0')
	}
	return n, true
}

func parseColour(name string) (tty.Color, bool) {
	name = strings.ToLower(strings.TrimSpace(name))
	if n, ok := colourNames[name]; ok {
		return tty.Palette(n), true
	}
	switch {
	case name == "default" || name == "base":
		return tty.ColorDefault, true

	case strings.HasPrefix(name, "color"):
		if n, ok := digits(name[len("color"):]); ok && n <= 255 {
			return tty.Palette(n), true
		}

	case strings.HasPrefix(name, "gray"):
		// The 24 greys at the end of the 256 colours.
		if n, ok := digits(name[len("gray"):]); ok && n <= 23 {
			return tty.Palette(232 + n), true
		}

	case strings.HasPrefix(name, "rgb") && len(name) == len("rgb000"):
		// The cube of 6 x 6 x 6 colours that follows the first sixteen.
		n := 0
		for _, c := range []byte(name[len("rgb"):]) {
			if c < '0' || c > '5' {
				return 0, false
			}
			n = n*6 + int(c-'0')
		}
		return tty.Palette(16 + n), true

	case strings.HasPrefix(name, "#"):
		hex := name[1:]
		if len(hex) == 3 { // "#abc" is short for "#aabbcc"
			hex = string([]byte{hex[0], hex[0], hex[1], hex[1], hex[2], hex[2]})
		}
		if len(hex) != 6 {
			return 0, false
		}
		var rgb [3]uint8
		for i := range rgb {
			hi, okHi := hexDigit(hex[2*i])
			lo, okLo := hexDigit(hex[2*i+1])
			if !okHi || !okLo {
				return 0, false
			}
			rgb[i] = hi<<4 | lo
		}
		return tty.RGB(rgb[0], rgb[1], rgb[2]), true
	}
	return 0, false
}

func hexDigit(c byte) (uint8, bool) {
	switch {
	case c >= '0' && c <= '9':
		return c - '0', true
	case c >= 'a' && c <= 'f':
		return c - 'a' + 10, true
	}
	return 0, false
}
