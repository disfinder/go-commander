// Part of go-commander.
// SPDX-License-Identifier: GPL-3.0-or-later

//go:build !js && !wasm

package tty

import (
	"errors"
	"testing"
	"time"

	"github.com/gdamore/tcell/v3"
	"github.com/gdamore/tcell/v3/vt"
)

// newMockBackend returns the real tcell backend attached to tcell's terminal
// emulator, so a test exercises escape sequences in both directions.
func newMockBackend(t *testing.T, cols, lines int) (vt.MockTerm, *tcellScreen) {
	t.Helper()
	mt := vt.NewMockTerm(vt.MockOptSize{X: vt.Col(cols), Y: vt.Row(lines)})
	s, err := tcell.NewTerminfoScreenFromTty(mt)
	if err != nil {
		t.Fatalf("tcell screen: %v", err)
	}
	if err := s.Init(); err != nil {
		t.Fatalf("tcell init: %v", err)
	}
	scr := newTcellScreen(s)
	t.Cleanup(scr.Fini)
	return mt, scr
}

func mockCell(mt vt.MockTerm, x, y int) vt.Cell {
	return mt.GetCell(vt.Coord{X: vt.Col(x), Y: vt.Row(y)})
}

func TestBackendDrawsThroughTcell(t *testing.T) {
	mt, scr := newMockBackend(t, 20, 5)

	if cols, lines := scr.Size(); cols != 20 || lines != 5 {
		t.Fatalf("Size() = %d, %d", cols, lines)
	}

	scr.SetCell(0, 0, "h", Style{})
	scr.SetCell(1, 0, "i", Style{Fg: Palette(11), Bg: Palette(4), Attrs: AttrBold})
	scr.SetCell(3, 0, "世", Style{})
	scr.Show()

	if c := mockCell(mt, 0, 0); c.C != "h" {
		t.Errorf("terminal cell 0,0 = %q", c.C)
	}
	if c := mockCell(mt, 1, 0); c.C != "i" {
		t.Errorf("terminal cell 1,0 = %q", c.C)
	}
	if c := mockCell(mt, 3, 0); c.C != "世" || c.W != 2 {
		t.Errorf("terminal cell 3,0 = %q width %d", c.C, c.W)
	}

	if s, st := scr.GetCell(1, 0); s != "i" || st.Attrs != AttrBold {
		t.Errorf("GetCell(1,0) = %q %+v", s, st)
	}
	if s, _ := scr.GetCell(4, 0); s != "" {
		t.Errorf("the right half of a wide cluster reads as empty, got %q", s)
	}

	// Writing over the right half of a wide cluster blanks its left half, on
	// our side and on the terminal.
	scr.SetCell(4, 0, "x", Style{})
	scr.Show()
	if s, _ := scr.GetCell(3, 0); s != " " {
		t.Errorf("GetCell(3,0) after overwrite = %q", s)
	}
	if c := mockCell(mt, 3, 0); c.C != " " {
		t.Errorf("terminal cell 3,0 after overwrite = %q", c.C)
	}
	if c := mockCell(mt, 4, 0); c.C != "x" {
		t.Errorf("terminal cell 4,0 after overwrite = %q", c.C)
	}
}

// nextKey waits for the next key press. tcell announces the terminal size with
// a resize event when it starts, so resize events are skipped here.
func nextKey(scr Screen) Event {
	for {
		ev := scr.PollEvent(true)
		if _, isResize := ev.(EventResize); !isResize {
			return ev
		}
	}
}

func TestBackendDeliversKeys(t *testing.T) {
	mt, scr := newMockBackend(t, 20, 5)

	// Nothing was typed: a poll that does not block must not invent a key.
	for i := 0; i < 5; i++ {
		if ev, isKey := scr.PollEvent(false).(EventKey); isKey {
			t.Fatalf("nothing typed, yet got %#v", ev)
		}
	}

	steps := []struct {
		name string
		tap  vt.Key
		want Key
	}{
		{"letter", vt.KeyX, Char('x')},
		{"F5", vt.KeyF5, F(5)},
		{"F10", vt.KeyF10, F(10)},
		{"up", vt.KeyUp, Named(KeyUp)},
		{"page up", vt.KeyPgUp, Named(KeyPageUp)},
		{"insert", vt.KeyInsert, Named(KeyInsert)},
		{"tab", vt.KeyTab, Named(KeyTab)},
		{"enter", vt.KeyEnter, Named(KeyEnter)},
	}
	for _, st := range steps {
		mt.KeyTap(st.tap)
		got := nextKey(scr)
		if got != (EventKey{Key: st.want}) {
			t.Fatalf("%s: got %#v, want key %v", st.name, got, st.want)
		}
	}
}

// The bytes a terminal sends for Escape typed twice in a row, and for Escape
// followed by a key, as they reach the program in one piece.
func TestBackendEscapeSequencesTypedFast(t *testing.T) {
	steps := []struct {
		name string
		raw  string
		want Key
	}{
		{"Escape twice is one Escape", "\x1b\x1b", Named(KeyEsc)},
		{"Escape and a digit is a function key", "\x1b5", F(5)},
		{"Escape and 0 is F10", "\x1b0", F(10)},
		{"Escape and a letter is Alt with the letter", "\x1bx", AltKey('x')},
	}
	for _, st := range steps {
		mt, scr := newMockBackend(t, 20, 5)
		mt.SendRaw([]byte(st.raw))
		if got := nextKey(scr); got != (EventKey{Key: st.want}) {
			t.Errorf("%s: got %#v, want key %v", st.name, got, st.want)
		}
		// And nothing else: no second key from the same bytes.
		mt.KeyTap(vt.KeyX)
		if got := nextKey(scr); got != (EventKey{Key: Char('x')}) {
			t.Errorf("%s: a stray key followed: %#v", st.name, got)
		}
	}
}

// A character that is made of several code points (a letter and an accent
// that combines with it, an emoji with a modifier) must arrive whole, however
// the terminal library groups what it reads.
func TestBackendDeliversEveryCodePointOfACharacter(t *testing.T) {
	for _, typed := range []string{
		"e" + string(rune(0x301)),                         // e, combining acute accent
		string(rune(0x1F44D)) + string(rune(0x1F3FD)),     // thumbs up, skin tone
		string(rune(0x4e16)) + string(rune(0x754c)) + "a", // two wide characters and a letter
	} {
		mt, scr := newMockBackend(t, 20, 5)
		mt.SendRaw([]byte(typed))
		var got []rune
		for range []rune(typed) {
			ev, ok := nextKey(scr).(EventKey)
			if !ok {
				t.Fatalf("typed %q: no key event", typed)
			}
			r, isChar := ev.Key.Rune()
			if !isChar {
				t.Fatalf("typed %q: got the key %v, which types nothing", typed, ev.Key)
			}
			got = append(got, r)
		}
		if string(got) != typed {
			t.Errorf("typed %q, received %q", typed, string(got))
		}
	}
}

// The terminal library may also hand over a character of several code points
// as one key event (it says so for "composed sequences"). Nothing of it may
// be dropped.
func TestBackendSplitsAComposedKeyEvent(t *testing.T) {
	_, scr := newMockBackend(t, 20, 5)
	composed := "e" + string(rune(0x301))
	scr.s.EventQ() <- tcell.NewEventKey(tcell.KeyRune, composed, tcell.ModNone)
	scr.s.EventQ() <- tcell.NewEventKey(tcell.KeyRune, "x", tcell.ModNone)

	want := []Key{Char('e'), Char(0x301), Char('x')}
	for i, w := range want {
		if got := nextKey(scr); got != (EventKey{Key: w}) {
			t.Fatalf("key %d: got %#v, want %v", i, got, w)
		}
	}
	// A poll that does not wait hands out what is left of such an event too.
	scr.s.EventQ() <- tcell.NewEventKey(tcell.KeyRune, composed, tcell.ModNone)
	if got := nextKey(scr); got != (EventKey{Key: Char('e')}) {
		t.Fatalf("got %#v", got)
	}
	if got := scr.PollEvent(false); got != (EventKey{Key: Char(0x301)}) {
		t.Fatalf("the rest of the character: got %#v", got)
	}
}

// When the terminal goes away, the terminal library says so with an error
// event. A program that waits for a key must then be told, or it waits for
// ever.
func TestBackendReportsALostTerminal(t *testing.T) {
	_, scr := newMockBackend(t, 20, 5)
	scr.s.EventQ() <- tcell.NewEventError(errors.New("input/output error"))
	done := make(chan Event, 1)
	go func() { done <- nextKey(scr) }()
	select {
	case ev := <-done:
		if ev != nil {
			t.Errorf("got %#v, want nil: the terminal is gone", ev)
		}
	case <-time.After(2 * time.Second):
		t.Fatalf("the program still waits for a key from a terminal that is gone")
	}
}

// pollWithin calls PollEvent and fails the test if the call takes too long.
func pollWithin(t *testing.T, scr Screen, block bool, what string) Event {
	t.Helper()
	done := make(chan Event, 1)
	go func() { done <- scr.PollEvent(block) }()
	select {
	case ev := <-done:
		return ev
	case <-time.After(2 * time.Second):
		t.Fatalf("%s: the program waits for a key from a terminal that is gone", what)
		return nil
	}
}

// A terminal that is gone stays gone. The first to learn of it may have been
// a dialog, or work that only looked whether a key had been pressed. Whoever
// waits for a key after that must be told as well: the terminal library says
// it only once.
func TestBackendALostTerminalStaysLost(t *testing.T) {
	for _, waited := range []bool{true, false} {
		_, scr := newMockBackend(t, 20, 5)
		for len(scr.s.EventQ()) > 0 { // the size of the terminal, announced at the start
			scr.PollEvent(false)
		}
		scr.s.EventQ() <- tcell.NewEventError(errors.New("input/output error"))
		if ev := pollWithin(t, scr, waited, "the first to ask"); ev != nil {
			t.Fatalf("waited %v: the first to ask got %#v, want nil", waited, ev)
		}
		for _, block := range []bool{false, true} {
			if ev := pollWithin(t, scr, block, "asked again"); ev != nil {
				t.Errorf("waited %v: asked again (block %v), got %#v, want nil", waited, block, ev)
			}
		}
	}
}

// After Fini there is no terminal to wait at either.
func TestBackendNoKeysAfterFini(t *testing.T) {
	_, scr := newMockBackend(t, 20, 5)
	for len(scr.s.EventQ()) > 0 { // the size of the terminal, announced at the start
		scr.PollEvent(false)
	}
	scr.Fini()
	for _, block := range []bool{true, false, true} {
		if ev := pollWithin(t, scr, block, "after Fini"); ev != nil {
			t.Errorf("after Fini (block %v): got %#v, want nil", block, ev)
		}
	}
}

// What was typed before the terminal was handed to another program, and has
// not been read yet, was typed for that program or by mistake. It must not
// be acted on when the terminal comes back, minutes later.
func TestBackendForgetsKeysWhenTheTerminalIsHandedOver(t *testing.T) {
	mt, scr := newMockBackend(t, 20, 5)
	for len(scr.s.EventQ()) > 0 {
		scr.PollEvent(false)
	}
	mt.KeyTap(vt.KeyX)
	deadline := time.Now().Add(2 * time.Second)
	for len(scr.s.EventQ()) == 0 { // until the key has come through the terminal
		if time.Now().After(deadline) {
			t.Fatalf("the key never arrived")
		}
		time.Sleep(time.Millisecond)
	}

	// (The terminal is not taken back here: the terminal emulator that
	// stands in for a real one cannot be started twice without a data race
	// of its own.)
	if err := scr.Suspend(); err != nil {
		t.Fatal(err)
	}
	if n := len(scr.s.EventQ()); n != 0 {
		t.Errorf("%d events from before the hand-over are still waiting", n)
	}
	if ev := scr.PollEvent(false); ev != nil {
		t.Errorf("an event from before the hand-over was delivered after it: %#v", ev)
	}
}
