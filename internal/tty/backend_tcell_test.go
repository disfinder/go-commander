// Part of go-commander.
// SPDX-License-Identifier: GPL-3.0-or-later

//go:build (!js && !wasm) || (js && wasm)

package tty

import (
	"testing"

	"github.com/gdamore/tcell/v3"
)

func TestTranslateKey(t *testing.T) {
	const (
		none  = tcell.ModNone
		shift = tcell.ModShift
		ctrl  = tcell.ModCtrl
		alt   = tcell.ModAlt
	)
	tests := []struct {
		name string
		key  tcell.Key
		str  string
		mod  tcell.ModMask
		want Key
	}{
		{"letter", tcell.KeyRune, "a", none, Char('a')},
		{"capital", tcell.KeyRune, "A", none, Char('A')},
		{"non-ASCII letter", tcell.KeyRune, "я", none, Char('я')},
		{"punctuation", tcell.KeyRune, "+", none, Char('+')},
		{"space", tcell.KeyRune, " ", none, Char(' ')},
		{"alt-letter", tcell.KeyRune, "a", alt, AltKey('a')},
		{"meta counts as alt", tcell.KeyRune, "a", tcell.ModMeta, AltKey('a')},
		{"alt-shift-letter is alt plus the capital", tcell.KeyRune, "h", alt | shift, AltKey('H')},
		{"alt plus a capital", tcell.KeyRune, "H", alt | shift, AltKey('H')},
		{"alt plus shifted punctuation", tcell.KeyRune, "?", alt | shift, AltKey('?')},

		// tcell reports Ctrl plus a letter in two shapes, depending on the
		// keyboard protocol the terminal speaks.
		{"ctrl-letter, old shape", tcell.KeyCtrlA, "a", ctrl, CtrlKey('a')},
		{"ctrl-letter, old shape without the modifier", tcell.KeyCtrlR, "", none, CtrlKey('r')},
		{"ctrl-letter, new shape", tcell.KeyRune, "a", ctrl, CtrlKey('a')},
		{"ctrl-backslash", tcell.KeyRune, "\\", ctrl, CtrlKey('\\')},
		{"ctrl-space", tcell.KeyRune, " ", ctrl, CtrlKey(' ')},
		{"ctrl-alt-letter", tcell.KeyCtrlX, "x", ctrl | alt, CtrlKey('x').With(Alt)},

		{"enter", tcell.KeyEnter, "", none, Named(KeyEnter)},
		{"alt-enter", tcell.KeyEnter, "", alt, Named(KeyEnter).With(Alt)},
		{"ctrl-shift-enter", tcell.KeyEnter, "", ctrl | shift, Named(KeyEnter).With(Ctrl | Shift)},
		{"tab", tcell.KeyTab, "", none, Named(KeyTab)},
		{"shift-tab", tcell.KeyTab, "", shift, Named(KeyTab).With(Shift)},
		{"back tab is shift-tab", tcell.KeyBacktab, "", none, Named(KeyTab).With(Shift)},
		{"escape", tcell.KeyEsc, "", none, Named(KeyEsc)},
		{"backspace", tcell.KeyBackspace, "", none, Named(KeyBackspace)},
		{"alt-backspace", tcell.KeyBackspace, "", alt, Named(KeyBackspace).With(Alt)},
		{"delete", tcell.KeyDelete, "", none, Named(KeyDelete)},
		{"insert", tcell.KeyInsert, "", none, Named(KeyInsert)},

		{"up", tcell.KeyUp, "", none, Named(KeyUp)},
		{"down", tcell.KeyDown, "", none, Named(KeyDown)},
		{"left", tcell.KeyLeft, "", none, Named(KeyLeft)},
		{"right", tcell.KeyRight, "", none, Named(KeyRight)},
		{"home", tcell.KeyHome, "", none, Named(KeyHome)},
		{"end", tcell.KeyEnd, "", none, Named(KeyEnd)},
		{"page up", tcell.KeyPgUp, "", none, Named(KeyPageUp)},
		{"page down", tcell.KeyPgDn, "", none, Named(KeyPageDown)},
		{"shift-up", tcell.KeyUp, "", shift, Named(KeyUp).With(Shift)},
		{"ctrl-page up", tcell.KeyPgUp, "", ctrl, Named(KeyPageUp).With(Ctrl)},

		{"F5", tcell.KeyF5, "", none, F(5)},
		{"F10", tcell.KeyF10, "", none, F(10)},
		{"F12", tcell.KeyF12, "", none, F(12)},
		{"shift-F3", tcell.KeyF3, "", shift, F(3).With(Shift)},
		{"ctrl-F4", tcell.KeyF4, "", ctrl, F(4).With(Ctrl)},
		{"F24", tcell.KeyF24, "", none, F(24)},

		{"a function key we have no code for", tcell.KeyF25, "", none, Key{}},
		{"a key we have no code for", tcell.KeyPause, "", none, Key{}},
		{"an empty character", tcell.KeyRune, "", none, Key{}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := translateKey(tt.key, tt.str, tt.mod); got != tt.want {
				t.Errorf("translateKey(%v, %q, %v) = %v, want %v", tt.key, tt.str, tt.mod, got, tt.want)
			}
		})
	}
}

func TestTranslateStyle(t *testing.T) {
	var def tcell.Style
	if got := translateStyle(Style{}, 256); got != def {
		t.Errorf("the zero Style must become tcell's default style")
	}

	st := translateStyle(Style{Fg: Palette(11), Bg: Palette(4), Attrs: AttrBold | AttrUnderline}, 256)
	if st.GetForeground() != tcell.PaletteColor(11) || st.GetBackground() != tcell.PaletteColor(4) {
		t.Errorf("palette colours: %v on %v", st.GetForeground(), st.GetBackground())
	}
	if !st.HasBold() || !st.HasUnderline() || st.HasReverse() || st.HasItalic() || st.HasBlink() {
		t.Errorf("attributes are wrong")
	}

	st = translateStyle(Style{Fg: RGB(1, 2, 3), Attrs: AttrReverse | AttrItalic | AttrBlink}, 256)
	if st.GetForeground() != tcell.NewRGBColor(1, 2, 3) || st.GetBackground() != tcell.ColorDefault {
		t.Errorf("RGB or default colour is wrong")
	}
	if !st.HasReverse() || !st.HasItalic() || !st.HasBlink() || st.HasBold() {
		t.Errorf("attributes are wrong")
	}

	st = translateStyle(Style{Attrs: AttrDim | AttrReverse}, 256)
	if !st.HasDim() || !st.HasReverse() || st.HasBold() {
		t.Errorf("dim: dim=%v reverse=%v bold=%v", st.HasDim(), st.HasReverse(), st.HasBold())
	}
	if translateStyle(Style{Attrs: AttrBold}, 256).HasDim() {
		t.Errorf("bold must not turn on dim")
	}

	// A terminal with eight colours has no bright ones. A bright foreground is
	// then drawn as its base colour in bold, which such terminals show
	// brighter, and a bright background as its base colour.
	st = translateStyle(Style{Fg: Palette(11), Bg: Palette(12)}, 8)
	if st.GetForeground() != tcell.PaletteColor(3) || !st.HasBold() {
		t.Errorf("bright foreground on 8 colours: %v bold=%v", st.GetForeground(), st.HasBold())
	}
	if st.GetBackground() != tcell.PaletteColor(4) {
		t.Errorf("bright background on 8 colours: %v", st.GetBackground())
	}
}
