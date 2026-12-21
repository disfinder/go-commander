// Part of go-commander.
// SPDX-License-Identifier: GPL-3.0-or-later

package app

import (
	"strings"
	"testing"
	"time"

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

// stuck is a screen that cannot be given back: Fini never returns, as with a
// terminal that takes no more output.
type stuck struct {
	tty.Screen
	forEver chan struct{}
}

func (s stuck) Fini() { <-s.forEver }

// shortLimit makes giving the terminal back give up soon, for one test.
func shortLimit(t *testing.T) {
	t.Helper()
	old := finiLimit
	finiLimit = 50 * time.Millisecond
	t.Cleanup(func() { finiLimit = old })
}

// If the terminal cannot be given back after a panic, the panic must still
// come out. Waiting for ever for the terminal would hide it.
func TestPanicComesOutEvenIfTheTerminalIsStuck(t *testing.T) {
	shortLimit(t)
	w := newWorld(t, 80, 12)
	sys := w.system()
	forEver := make(chan struct{})
	t.Cleanup(func() { close(forEver) })
	sys.Open = func() (tty.Screen, error) { return stuck{crashing{w.scr}, forEver}, nil }

	panicked := make(chan any, 1)
	go func() {
		defer func() { panicked <- recover() }()
		Main([]string{Name, w.left, w.right}, sys)
	}()
	select {
	case bug := <-panicked:
		if bug == nil || !strings.Contains(bug.(string), "a bug") {
			t.Errorf("the panic was swallowed: recovered %v", bug)
		}
	case <-time.After(5 * time.Second):
		t.Fatalf("the program waits for a terminal that takes nothing, and the panic is never seen")
	}
}
