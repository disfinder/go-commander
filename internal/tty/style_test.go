// Part of go-commander.
// SPDX-License-Identifier: GPL-3.0-or-later

package tty

import "testing"

func TestColor(t *testing.T) {
	var zero Color
	if !zero.IsDefault() {
		t.Errorf("the zero Color must be the terminal default")
	}
	if ColorDefault != zero {
		t.Errorf("ColorDefault must be the zero value")
	}

	for _, n := range []int{0, 1, 7, 15, 16, 255} {
		c := Palette(n)
		if c.IsDefault() || c.IsRGB() {
			t.Errorf("Palette(%d) misclassified", n)
		}
		if got, ok := c.Index(); !ok || got != n {
			t.Errorf("Palette(%d).Index() = %d, %v", n, got, ok)
		}
	}
	if Palette(0) == ColorDefault {
		t.Errorf("black must differ from the default colour")
	}
	if !Palette(-1).IsDefault() || !Palette(256).IsDefault() {
		t.Errorf("out-of-range palette indexes must fall back to the default colour")
	}

	c := RGB(0x12, 0x34, 0x56)
	if !c.IsRGB() || c.IsDefault() {
		t.Errorf("RGB colour misclassified")
	}
	if r, g, b := c.RGB(); r != 0x12 || g != 0x34 || b != 0x56 {
		t.Errorf("RGB round trip = %x %x %x", r, g, b)
	}
	if _, ok := c.Index(); ok {
		t.Errorf("an RGB colour has no palette index")
	}
	if RGB(0, 0, 0) == ColorDefault || RGB(0, 0, 0) == Palette(0) {
		t.Errorf("RGB black must be distinct from default and from palette black")
	}
}

func TestStyleZeroValueIsDefault(t *testing.T) {
	var s Style
	if !s.Fg.IsDefault() || !s.Bg.IsDefault() || s.Attrs != 0 {
		t.Errorf("zero Style must be default colours without attributes: %+v", s)
	}
}
