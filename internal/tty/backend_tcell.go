// Part of go-commander.
// SPDX-License-Identifier: GPL-3.0-or-later

// The constraint below is tcell's own: it is the set of targets on which
// tcell's terminal screen exists. Everywhere else backend_stub.go is used.

//go:build (!js && !wasm) || (js && wasm)

package tty

import (
	"time"
	"unicode/utf8"

	"github.com/gdamore/tcell/v3"
)

// tcellScreen is the real terminal, driven by tcell.
type tcellScreen struct {
	s      tcell.Screen
	grid   cellGrid // what we have drawn; answers GetCell
	colors int
	esc    escPrefix
	more   []Key // what is left of a key event that held several code points
	gone   bool  // the terminal is gone: no event will ever come again
}

// Open takes over the terminal the program runs on.
func Open() (Screen, error) {
	s, err := openTcell()
	if err != nil {
		return nil, err
	}
	if err := s.Init(); err != nil {
		return nil, err
	}
	return newTcellScreen(s), nil
}

// newTcellScreen wraps an initialised tcell screen.
func newTcellScreen(s tcell.Screen) *tcellScreen {
	cols, lines := s.Size()
	return &tcellScreen{
		s:      s,
		grid:   newCellGrid(cols, lines),
		colors: s.Colors(),
		esc:    escPrefix{timeout: DefaultEscTimeout},
	}
}

// Size implements Screen.
func (t *tcellScreen) Size() (cols, lines int) { return t.s.Size() }

// fitGrid makes the cell grid follow the terminal size.
func (t *tcellScreen) fitGrid() {
	if cols, lines := t.s.Size(); cols != t.grid.cols || lines != t.grid.lines {
		t.grid.resize(cols, lines)
	}
}

// SetCell implements Screen.
func (t *tcellScreen) SetCell(x, y int, cluster string, style Style) {
	t.fitGrid()
	if !t.grid.set(x, y, cluster, style) {
		return
	}
	t.s.Put(x, y, cluster, translateStyle(style, t.colors))

	// Writing over half of a wide cluster blanks its other half in the grid;
	// tell tcell about those cells too, so that both stay identical.
	for _, nx := range [...]int{x - 1, x + 1, x + 2} {
		if c := t.grid.get(nx, y); c.s == " " {
			t.s.Put(nx, y, " ", translateStyle(c.style, t.colors))
		}
	}
}

// GetCell implements Screen.
func (t *tcellScreen) GetCell(x, y int) (string, Style) {
	t.fitGrid()
	c := t.grid.get(x, y)
	return c.s, c.style
}

// ShowCursor implements Screen.
func (t *tcellScreen) ShowCursor(x, y int) { t.s.ShowCursor(x, y) }

// HideCursor implements Screen.
func (t *tcellScreen) HideCursor() { t.s.HideCursor() }

// Show implements Screen.
func (t *tcellScreen) Show() { t.s.Show() }

// Sync implements Screen.
func (t *tcellScreen) Sync() { t.s.Sync() }

// Suspend implements Screen. Keys that were typed and have not been read by
// now are dropped. They came after the key that made the program hand the
// terminal over, so they were meant for whoever gets it, or were a slip; to
// act on them when the terminal comes back, perhaps much later, would be to
// do something the user is not looking for.
func (t *tcellScreen) Suspend() error {
	if err := t.s.Suspend(); err != nil {
		return err
	}
	t.more = nil
	for q := t.s.EventQ(); ; {
		select {
		case ev, open := <-q:
			if _, lost := ev.(*tcell.EventError); lost || !open {
				t.gone = true
				return nil
			}
		default:
			return nil
		}
	}
}

// Resume implements Screen.
func (t *tcellScreen) Resume() error { return t.s.Resume() }

// Fini implements Screen.
func (t *tcellScreen) Fini() { t.s.Fini() }

// PollEvent implements Screen. Keys pass through the Escape-prefix handling,
// so a lone Escape is delivered only after its waiting time.
//
// Once the terminal is gone, every call says so. tcell reports it a single
// time, and the one who is told is not always the one who can act on it: it
// may be a dialog, or work that only looks whether a key has been pressed.
func (t *tcellScreen) PollEvent(block bool) Event {
	q := t.s.EventQ()
	for {
		if t.gone {
			return nil
		}
		if len(t.more) > 0 {
			k := t.more[0]
			t.more = t.more[1:]
			return EventKey{Key: k}
		}
		now := time.Now()
		if k, ok := t.esc.expire(now); ok {
			return EventKey{Key: k}
		}

		var ev tcell.Event
		var open bool
		switch {
		case !block:
			select {
			case ev, open = <-q:
			default:
				return nil
			}
		case t.esc.pending:
			timer := time.NewTimer(t.esc.wait(now))
			select {
			case ev, open = <-q:
				timer.Stop()
			case <-timer.C:
				continue // the Escape's time is over: deliver it
			}
		default:
			ev, open = <-q
		}
		if !open {
			t.gone = true
			continue
		}

		switch ev := ev.(type) {
		case *tcell.EventKey:
			if !ev.Pressed() {
				continue
			}
			raw := translateKey(ev.Key(), ev.Str(), ev.Modifiers())
			if raw == (Key{}) {
				continue
			}
			// A character of several code points (a letter with an accent
			// that combines with it, say) can come as one event. A Key holds
			// one code point, so the others follow as keys of their own.
			if _, typed := raw.Rune(); typed && ev.Key() == tcell.KeyRune {
				for i, r := range ev.Str() {
					if i > 0 {
						t.more = append(t.more, Char(r))
					}
				}
			}
			if k, ok := t.esc.feed(raw, time.Now()); ok {
				return EventKey{Key: k}
			}
		case *tcell.EventResize:
			cols, lines := ev.Size()
			t.grid.resize(cols, lines)
			return EventResize{Cols: cols, Lines: lines}
		case *tcell.EventError:
			// Reading from the terminal failed: it is gone. No key will
			// ever come, and the queue is not closed to say so.
			t.gone = true
		}
	}
}

// tcellKeys maps tcell's named keys to ours.
var tcellKeys = map[tcell.Key]Key{
	tcell.KeyEnter:     Named(KeyEnter),
	tcell.KeyTab:       Named(KeyTab),
	tcell.KeyBacktab:   Named(KeyTab).With(Shift),
	tcell.KeyEsc:       Named(KeyEsc),
	tcell.KeyBackspace: Named(KeyBackspace),
	tcell.KeyDelete:    Named(KeyDelete),
	tcell.KeyInsert:    Named(KeyInsert),
	tcell.KeyUp:        Named(KeyUp),
	tcell.KeyDown:      Named(KeyDown),
	tcell.KeyLeft:      Named(KeyLeft),
	tcell.KeyRight:     Named(KeyRight),
	tcell.KeyHome:      Named(KeyHome),
	tcell.KeyEnd:       Named(KeyEnd),
	tcell.KeyPgUp:      Named(KeyPageUp),
	tcell.KeyPgDn:      Named(KeyPageDown),
}

// translateKey converts a tcell key event to a Key in normal form. It returns
// the zero Key for keys we have no code for.
func translateKey(key tcell.Key, str string, mod tcell.ModMask) Key {
	var k Key
	switch {
	case key == tcell.KeyRune:
		r, size := utf8.DecodeRuneInString(str)
		if size == 0 || r == utf8.RuneError {
			return Key{}
		}
		k = Char(r)
	case key >= tcell.KeyCtrlA && key <= tcell.KeyCtrlZ:
		// The older way terminals report Ctrl plus a letter.
		k = CtrlKey('a' + rune(key-tcell.KeyCtrlA))
	case key >= tcell.KeyF1 && key <= tcell.KeyF64:
		if k = F(1 + int(key-tcell.KeyF1)); k == (Key{}) {
			return Key{}
		}
	default:
		var ok bool
		if k, ok = tcellKeys[key]; !ok {
			return Key{}
		}
	}

	if mod&tcell.ModShift != 0 {
		k.Mod |= Shift
	}
	if mod&tcell.ModCtrl != 0 {
		k.Mod |= Ctrl
	}
	if mod&(tcell.ModAlt|tcell.ModMeta) != 0 {
		k.Mod |= Alt
	}
	return Normalize(k)
}

// translateStyle converts a Style for a terminal with the given number of
// colours.
func translateStyle(st Style, colors int) tcell.Style {
	var out tcell.Style
	attrs := st.Attrs

	fg, bg := st.Fg, st.Bg
	if colors > 0 && colors <= 8 {
		// Eight colours means no bright ones. A bright foreground is drawn as
		// its base colour in bold, which such terminals show brighter; a
		// bright background as its base colour.
		if n, ok := fg.Index(); ok && n >= 8 && n < 16 {
			fg = Palette(n - 8)
			attrs |= AttrBold
		}
		if n, ok := bg.Index(); ok && n >= 8 && n < 16 {
			bg = Palette(n - 8)
		}
	}

	out = out.Foreground(translateColor(fg)).Background(translateColor(bg))
	if attrs&AttrBold != 0 {
		out = out.Bold(true)
	}
	if attrs&AttrItalic != 0 {
		out = out.Italic(true)
	}
	if attrs&AttrUnderline != 0 {
		out = out.Underline(true)
	}
	if attrs&AttrReverse != 0 {
		out = out.Reverse(true)
	}
	if attrs&AttrBlink != 0 {
		out = out.Blink(true)
	}
	if attrs&AttrDim != 0 {
		out = out.Dim(true)
	}
	return out
}

func translateColor(c Color) tcell.Color {
	if c.IsRGB() {
		r, g, b := c.RGB()
		return tcell.NewRGBColor(int32(r), int32(g), int32(b))
	}
	if n, ok := c.Index(); ok {
		return tcell.PaletteColor(n)
	}
	return tcell.ColorDefault
}
