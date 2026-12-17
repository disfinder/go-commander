// Part of go-commander.
// SPDX-License-Identifier: GPL-3.0-or-later

package keys

import (
	"reflect"
	"testing"

	"github.com/disfinder/go-commander/internal/tty"
)

func TestActionNames(t *testing.T) {
	seen := map[string]Action{}
	for a := None + 1; a < numActions; a++ {
		name := a.String()
		if name == "" {
			t.Errorf("action %d has no name", a)
			continue
		}
		if other, dup := seen[name]; dup {
			t.Errorf("actions %d and %d share the name %q", other, a, name)
		}
		seen[name] = a
		if got, ok := ParseAction(name); !ok || got != a {
			t.Errorf("ParseAction(%q) = %d, %v; want %d", name, got, ok, a)
		}
	}
	if None.String() != "" || Action(-1).String() != "" || numActions.String() != "" {
		t.Errorf("only real actions have names")
	}
	for _, bad := range []string{"", "no-such-action", "Copy", " copy"} {
		if a, ok := ParseAction(bad); ok {
			t.Errorf("ParseAction(%q) = %d, want failure", bad, a)
		}
	}
}

func TestDefaultBindings(t *testing.T) {
	seen := map[tty.Key]Action{}
	for _, b := range defaultBindings {
		if b.key != tty.Normalize(b.key) || b.key == (tty.Key{}) {
			t.Errorf("default key %v for %v is not in normal form", b.key, b.action)
		}
		if other, dup := seen[b.key]; dup {
			t.Errorf("key %v is bound to both %v and %v", b.key, other, b.action)
		}
		seen[b.key] = b.action
	}

	m := Default()
	for a := None + 1; a < numActions; a++ {
		if len(m.Keys(a)) == 0 {
			t.Errorf("action %v has no key", a)
		}
	}

	// The keys every two-panel file manager shares, and the ones that keep
	// the program usable on a keyboard without Insert.
	want := map[tty.Key]Action{
		tty.F(3):                             View,
		tty.F(4):                             Edit,
		tty.F(5):                             Copy,
		tty.F(6):                             Move,
		tty.F(7):                             MakeDir,
		tty.F(8):                             Delete,
		tty.F(10):                            Quit,
		tty.Named(tty.KeyTab):                SwitchPanel,
		tty.Named(tty.KeyInsert):             ToggleMark,
		tty.Char(' '):                        ToggleMark,
		tty.Named(tty.KeyEnter):              Open,
		tty.Named(tty.KeyBackspace):          Parent,
		tty.Named(tty.KeyUp):                 CursorUp,
		tty.Named(tty.KeyDown):               CursorDown,
		tty.Char('+'):                        MarkPattern,
		tty.Char('-'):                        UnmarkPattern,
		tty.Char('*'):                        InvertMarks,
		tty.CtrlKey('r'):                     Reload,
		tty.Char('x'):                        None,
		tty.F(1):                             None,
		tty.Named(tty.KeyUp).With(tty.Shift): None,
	}
	for k, a := range want {
		if got := m.Lookup(k); got != a {
			t.Errorf("Lookup(%v) = %v, want %v", k, got, a)
		}
	}
}

func TestDefaultIsAFreshCopy(t *testing.T) {
	a, b := Default(), Default()
	a.Bind(tty.F(5), Quit)
	if b.Lookup(tty.F(5)) != Copy {
		t.Errorf("changing one default map changed another")
	}
}

func TestLookupNormalisesTheKey(t *testing.T) {
	m := NewMap()
	m.Bind(tty.Key{Code: 'U', Mod: tty.Ctrl}, SwapPanels)
	if m.Lookup(tty.CtrlKey('u')) != SwapPanels {
		t.Errorf("Ctrl-U bound in capitals is not found as Ctrl-u")
	}
	if m.Lookup(tty.Key{Code: 'U', Mod: tty.Ctrl}) != SwapPanels {
		t.Errorf("a key that is not in normal form is not looked up")
	}
}

func TestBind(t *testing.T) {
	m := NewMap()
	m.Bind(tty.F(5), Copy)
	m.Bind(tty.Char('c'), Copy)
	m.Bind(tty.F(6), Move)
	if got := m.Keys(Copy); !reflect.DeepEqual(got, []tty.Key{tty.F(5), tty.Char('c')}) {
		t.Errorf("Keys(Copy) = %v, want the keys in the order they were bound", got)
	}

	// A key has one action: binding it again moves it.
	m.Bind(tty.F(5), Delete)
	if m.Lookup(tty.F(5)) != Delete {
		t.Errorf("rebinding did not replace the action")
	}
	if got := m.Keys(Copy); !reflect.DeepEqual(got, []tty.Key{tty.Char('c')}) {
		t.Errorf("Keys(Copy) after rebinding F5 = %v", got)
	}

	// Binding to None frees the key.
	m.Bind(tty.Char('c'), None)
	if m.Lookup(tty.Char('c')) != None || len(m.Keys(Copy)) != 0 {
		t.Errorf("binding to None did not free the key")
	}
	if got := m.Keys(None); got != nil {
		t.Errorf("Keys(None) = %v, want nothing", got)
	}

	// The zero key is never bound.
	m.Bind(tty.Key{}, Quit)
	if m.Lookup(tty.Key{}) != None {
		t.Errorf("the zero key must not be bound")
	}
}

func TestUnbind(t *testing.T) {
	m := Default()
	m.Unbind(Copy)
	if len(m.Keys(Copy)) != 0 || m.Lookup(tty.F(5)) != None {
		t.Errorf("Unbind left a key on the action")
	}
	if m.Lookup(tty.F(6)) != Move {
		t.Errorf("Unbind removed keys of another action")
	}
}

func TestNilMapIsEmpty(t *testing.T) {
	var m *Map
	if m.Lookup(tty.F(5)) != None || m.Keys(Copy) != nil {
		t.Errorf("a nil map must behave as an empty one")
	}
}
