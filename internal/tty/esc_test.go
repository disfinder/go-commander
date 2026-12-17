// Part of go-commander.
// SPDX-License-Identifier: GPL-3.0-or-later

package tty

import (
	"testing"
	"time"
)

func TestEscPrefix(t *testing.T) {
	start := time.Unix(1000, 0)
	at := func(ms int) time.Time { return start.Add(time.Duration(ms) * time.Millisecond) }
	esc := Named(KeyEsc)

	t.Run("other keys pass straight through", func(t *testing.T) {
		e := escPrefix{timeout: time.Second}
		for _, k := range []Key{Char('a'), F(3), Named(KeyUp), AltKey('x'), Named(KeyEnter)} {
			if out, ok := e.feed(k, at(0)); !ok || out != k {
				t.Errorf("feed(%v) = %v, %v", k, out, ok)
			}
		}
	})

	t.Run("a lone Escape arrives when its waiting time is over", func(t *testing.T) {
		e := escPrefix{timeout: time.Second}
		if _, ok := e.feed(esc, at(0)); ok {
			t.Fatalf("Escape must wait for a possible second key")
		}
		if got := e.wait(at(400)); got != 600*time.Millisecond {
			t.Errorf("wait = %v, want 600ms", got)
		}
		if _, ok := e.expire(at(999)); ok {
			t.Fatalf("delivered too early")
		}
		if out, ok := e.expire(at(1000)); !ok || out != esc {
			t.Fatalf("expire = %v, %v", out, ok)
		}
		if _, ok := e.expire(at(9000)); ok {
			t.Errorf("an Escape is delivered only once")
		}
		if got := e.wait(at(9000)); got != 0 {
			t.Errorf("nothing is pending, yet wait = %v", got)
		}
	})

	second := []struct {
		name string
		in   Key
		want Key
	}{
		{"a digit is a function key", Char('5'), F(5)},
		{"zero is F10", Char('0'), F(10)},
		{"Escape is Escape", esc, esc},
		{"a letter is Alt plus the letter", Char('x'), AltKey('x')},
		{"a capital keeps its case", Char('X'), AltKey('X')},
		{"Enter is Alt-Enter", Named(KeyEnter), Named(KeyEnter).With(Alt)},
		{"an arrow is Alt plus the arrow", Named(KeyUp), Named(KeyUp).With(Alt)},
		{"Ctrl-letter gets Alt as well", CtrlKey('a'), CtrlKey('a').With(Alt)},
	}
	for _, s := range second {
		t.Run("after Escape, "+s.name, func(t *testing.T) {
			e := escPrefix{timeout: time.Second}
			e.feed(esc, at(0))
			out, ok := e.feed(s.in, at(200))
			if !ok || out != s.want {
				t.Errorf("got %v, %v; want %v", out, ok, s.want)
			}
			if _, pending := e.expire(at(5000)); pending {
				t.Errorf("the prefix must be used up")
			}
		})
	}

	// A terminal reports Escape followed at once by a key as Alt plus that
	// key, so Alt-digit has to work as a function key too.
	t.Run("Alt-digit is a function key", func(t *testing.T) {
		e := escPrefix{timeout: time.Second}
		for in, want := range map[Key]Key{
			AltKey('5'): F(5),
			AltKey('0'): F(10),
			AltKey('a'): AltKey('a'),
			Char('5'):   Char('5'),
		} {
			if out, ok := e.feed(in, at(0)); !ok || out != want {
				t.Errorf("feed(%v) = %v, %v; want %v", in, out, ok, want)
			}
		}
	})

	t.Run("with no timeout Escape is an ordinary key", func(t *testing.T) {
		e := escPrefix{}
		if out, ok := e.feed(esc, at(0)); !ok || out != esc {
			t.Errorf("feed(Escape) = %v, %v", out, ok)
		}
	})
}

// Escape typed twice in quick succession reaches us as one key: Alt with
// Escape. It means what two Escapes mean, a plain Escape.
func TestEscPrefixTakesAltEscapeForEscape(t *testing.T) {
	now := time.Unix(1000, 0)
	altEsc := Named(KeyEsc).With(Alt)

	e := escPrefix{timeout: DefaultEscTimeout}
	if k, ok := e.feed(altEsc, now); !ok || k != Named(KeyEsc) {
		t.Errorf("Alt-Escape gave %v, %v; want Escape at once", k, ok)
	}
	if e.pending {
		t.Errorf("nothing may be left waiting after Alt-Escape")
	}

	// The same when an Escape is already waiting.
	e.feed(Named(KeyEsc), now)
	if k, ok := e.feed(altEsc, now); !ok || k != Named(KeyEsc) || e.pending {
		t.Errorf("Escape and then Alt-Escape gave %v, %v, pending %v", k, ok, e.pending)
	}

	// With the prefix switched off, Alt-Escape is still Escape: there is no
	// other key it could be.
	off := escPrefix{}
	if k, ok := off.feed(altEsc, now); !ok || k != Named(KeyEsc) {
		t.Errorf("with the prefix off, Alt-Escape gave %v, %v", k, ok)
	}
}
