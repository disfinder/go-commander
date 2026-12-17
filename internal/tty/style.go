// Part of go-commander.
// SPDX-License-Identifier: GPL-3.0-or-later

package tty

// Color is a terminal colour: the terminal's default, one of the 256 palette
// colours, or a 24-bit RGB colour. The zero value is the terminal default.
type Color int32

// ColorDefault is the terminal's own default colour.
const ColorDefault Color = 0

const colorRGB Color = 1 << 24

// Palette returns palette colour n (0-255). Colours 0-7 are the ANSI colours
// (black, red, green, yellow, blue, magenta, cyan, white) and 8-15 their
// bright variants. An index outside 0-255 gives ColorDefault.
func Palette(n int) Color {
	if n < 0 || n > 255 {
		return ColorDefault
	}
	return Color(n + 1)
}

// RGB returns a 24-bit colour.
func RGB(r, g, b uint8) Color {
	return colorRGB | Color(r)<<16 | Color(g)<<8 | Color(b)
}

// IsDefault reports whether c is the terminal default colour.
func (c Color) IsDefault() bool { return c == ColorDefault }

// IsRGB reports whether c is a 24-bit colour.
func (c Color) IsRGB() bool { return c&colorRGB != 0 }

// Index returns the palette index of c. ok is false for the default colour and
// for RGB colours.
func (c Color) Index() (n int, ok bool) {
	if c.IsDefault() || c.IsRGB() {
		return 0, false
	}
	return int(c) - 1, true
}

// RGB returns the components of a 24-bit colour.
func (c Color) RGB() (r, g, b uint8) {
	return uint8(c >> 16), uint8(c >> 8), uint8(c)
}

// Attr is a set of text attributes.
type Attr uint8

// Text attributes.
const (
	AttrBold Attr = 1 << iota
	AttrItalic
	AttrUnderline
	AttrReverse
	AttrBlink
	AttrDim // fainter than normal; terminals without it show normal text
)

// Style is how a cell is drawn: foreground colour, background colour and
// attributes. The zero value is the terminal's default colours with no
// attributes.
type Style struct {
	Fg, Bg Color
	Attrs  Attr
}
