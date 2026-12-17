// Part of go-commander.
// SPDX-License-Identifier: GPL-3.0-or-later

package app

import (
	"strings"
	"testing"

	"github.com/disfinder/go-commander/internal/tty"
)

// crashing is a screen on which waiting for a key panics, as a bug somewhere
// in the program would.
type crashing struct{ *tty.MemScreen }

func (crashing) PollEvent(bool) tty.Event { panic("a bug") }

// A panic must not leave the terminal in the state the program keeps it in:
// raw, on the other screen, without a cursor. And the panic must still be
// reported.
func TestPanicGivesTheTerminalBackFirst(t *testing.T) {
	w := newWorld(t, 80, 12)
	sys := w.system()
	sys.Open = func() (tty.Screen, error) { return crashing{w.scr}, nil }

	var panicked any
	func() {
		defer func() { panicked = recover() }()
		Main([]string{Name, w.left, w.right}, sys)
	}()
	if panicked == nil || !strings.Contains(panicked.(string), "a bug") {
		t.Errorf("the panic was swallowed: recovered %v", panicked)
	}
	if w.scr.Finis != 1 {
		t.Errorf("the terminal was given back %d times before the panic went on, want once", w.scr.Finis)
	}
}
