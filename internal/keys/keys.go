// Part of go-commander.
// SPDX-License-Identifier: GPL-3.0-or-later

// Package keys names the things the user can do in the file manager (actions)
// and says which key does what (a Map).
package keys

import "github.com/disfinder/go-commander/internal/tty"

// Action is something the user can ask for with a key.
type Action int

// Actions.
const (
	None Action = iota
	Quit
	View
	Edit
	Copy
	Move
	MakeDir
	Delete
	SwitchPanel
	SwapPanels
	Reload
	Redraw
	ToggleHidden
	CursorUp
	CursorDown
	PageUp
	PageDown
	First
	Last
	Open
	Parent
	ToggleMark
	MarkPattern
	UnmarkPattern
	InvertMarks
	numActions
)

var actionNames = [numActions]string{
	Quit:          "quit",
	View:          "view",
	Edit:          "edit",
	Copy:          "copy",
	Move:          "move",
	MakeDir:       "make-dir",
	Delete:        "delete",
	SwitchPanel:   "switch-panel",
	SwapPanels:    "swap-panels",
	Reload:        "reload",
	Redraw:        "redraw",
	ToggleHidden:  "toggle-hidden",
	CursorUp:      "up",
	CursorDown:    "down",
	PageUp:        "page-up",
	PageDown:      "page-down",
	First:         "first",
	Last:          "last",
	Open:          "open",
	Parent:        "parent",
	ToggleMark:    "toggle-mark",
	MarkPattern:   "mark-pattern",
	UnmarkPattern: "unmark-pattern",
	InvertMarks:   "invert-marks",
}

// String returns the name of an action, or "" if there is no such action.
func (a Action) String() string {
	if a <= None || a >= numActions {
		return ""
	}
	return actionNames[a]
}

// ParseAction returns the action with the given name.
func ParseAction(name string) (Action, bool) {
	for a := None + 1; a < numActions; a++ {
		if actionNames[a] == name {
			return a, true
		}
	}
	return None, false
}

type binding struct {
	key    tty.Key
	action Action
}

// defaultBindings are the built-in keys. The function keys, Tab, Insert and
// the +, - and * of the number pad are what two-panel file managers have used
// since the 1980s. Space marks as well, because many keyboards have no Insert.
var defaultBindings = []binding{
	{tty.F(3), View},
	{tty.F(4), Edit},
	{tty.F(5), Copy},
	{tty.F(6), Move},
	{tty.F(7), MakeDir},
	{tty.F(8), Delete},
	{tty.F(10), Quit},

	{tty.Named(tty.KeyTab), SwitchPanel},
	{tty.CtrlKey('u'), SwapPanels},
	{tty.CtrlKey('r'), Reload},
	{tty.CtrlKey('l'), Redraw},
	{tty.AltKey('.'), ToggleHidden},

	{tty.Named(tty.KeyUp), CursorUp},
	{tty.Named(tty.KeyDown), CursorDown},
	{tty.Named(tty.KeyPageUp), PageUp},
	{tty.Named(tty.KeyPageDown), PageDown},
	{tty.Named(tty.KeyHome), First},
	{tty.Named(tty.KeyEnd), Last},
	{tty.Named(tty.KeyEnter), Open},
	{tty.Named(tty.KeyRight), Open},
	{tty.Named(tty.KeyBackspace), Parent},
	{tty.Named(tty.KeyLeft), Parent},

	{tty.Named(tty.KeyInsert), ToggleMark},
	{tty.Char(' '), ToggleMark},
	{tty.Char('+'), MarkPattern},
	{tty.Char('-'), UnmarkPattern},
	{tty.Char('*'), InvertMarks},
}

// Map says which key does what. A key has at most one action; an action can
// have several keys. A nil *Map has no keys.
type Map struct {
	bindings []binding // in the order in which the keys were bound
}

// NewMap returns a map without any key.
func NewMap() *Map { return &Map{} }

// Default returns the built-in keys.
func Default() *Map {
	return &Map{bindings: append([]binding(nil), defaultBindings...)}
}

// Bind makes a key do an action. The key loses the action it had before.
// Binding a key to None frees it.
func (m *Map) Bind(k tty.Key, a Action) {
	k = tty.Normalize(k)
	if k == (tty.Key{}) {
		return
	}
	kept := m.bindings[:0]
	for _, b := range m.bindings {
		if b.key != k {
			kept = append(kept, b)
		}
	}
	m.bindings = kept
	if a > None && a < numActions {
		m.bindings = append(m.bindings, binding{k, a})
	}
}

// Unbind frees all keys of an action.
func (m *Map) Unbind(a Action) {
	kept := m.bindings[:0]
	for _, b := range m.bindings {
		if b.action != a {
			kept = append(kept, b)
		}
	}
	m.bindings = kept
}

// Lookup returns the action of a key, or None.
func (m *Map) Lookup(k tty.Key) Action {
	if m == nil {
		return None
	}
	k = tty.Normalize(k)
	for _, b := range m.bindings {
		if b.key == k {
			return b.action
		}
	}
	return None
}

// Keys returns the keys of an action, in the order in which they were bound.
func (m *Map) Keys(a Action) []tty.Key {
	if m == nil {
		return nil
	}
	var keys []tty.Key
	for _, b := range m.bindings {
		if b.action == a {
			keys = append(keys, b.key)
		}
	}
	return keys
}
