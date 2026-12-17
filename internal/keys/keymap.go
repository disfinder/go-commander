// Part of go-commander.
// SPDX-License-Identifier: GPL-3.0-or-later

package keys

import (
	"fmt"
	"slices"

	"github.com/disfinder/go-commander/internal/keyfile"
	"github.com/disfinder/go-commander/internal/tty"
)

// keymapGroups are the groups of a keymap file of Midnight Commander that
// are about the file panels. The file has more: for the editor, the viewer,
// the menus and so on.
var keymapGroups = []string{"filemanager", "panel"}

// keymapActions says which action a name in those groups stands for. A name
// that is not here stands for something go-commander does not have.
var keymapActions = map[string]Action{
	"Quit":         Quit,
	"QuitQuiet":    Quit,
	"View":         View,
	"Edit":         Edit,
	"Copy":         Copy,
	"Move":         Move,
	"MakeDir":      MakeDir,
	"Delete":       Delete,
	"ChangePanel":  SwitchPanel,
	"Swap":         SwapPanels,
	"Reread":       Reload,
	"ShowHidden":   ToggleHidden,
	"Up":           CursorUp,
	"Down":         CursorDown,
	"PageUp":       PageUp,
	"PageDown":     PageDown,
	"Top":          First,
	"Bottom":       Last,
	"Enter":        Open,
	"CdChild":      Open,
	"CdParent":     Parent,
	"Mark":         ToggleMark,
	"Select":       MarkPattern,
	"Unselect":     UnmarkPattern,
	"SelectInvert": InvertMarks,
}

// ApplyKeymap changes the map as a keymap file of Midnight Commander says,
// so that people who have such a file can go on using it.
//
// The file is a key file. In its groups [filemanager] and [panel], each line
// names an action and the keys for it, separated by ";". The rules:
//
//   - An action the file names gets the keys the file gives it and loses
//     the ones it had.
//   - An action the file does not name keeps its keys.
//   - A key the file gives to something go-commander does not have is
//     freed, so that it does not do something else instead.
//   - Shift with F1 to F10 reaches a program as F11 to F20 on many
//     terminals, and that is how these files write such keys. Both forms
//     are bound.
//
// A key name that cannot be read is skipped and reported in problems; the
// rest of the file still counts. If the file as a whole cannot be read, the
// result is an error and the map stays as it was.
func (m *Map) ApplyKeymap(data []byte) (problems []string, err error) {
	file, err := keyfile.Parse(data)
	if err != nil {
		return nil, fmt.Errorf("keymap: %w", err)
	}

	type entry struct {
		action Action
		keys   []tty.Key
	}
	var entries []entry
	found := false
	for _, group := range keymapGroups {
		for _, name := range file.Keys(group) {
			found = true
			e := entry{action: keymapActions[name]}
			names, _ := file.List(group, name)
			for _, keyName := range names {
				if keyName == "" {
					continue
				}
				k, err := tty.ParseKey(keyName)
				if err != nil {
					if e.action != None {
						problems = append(problems, fmt.Sprintf("[%s] %s: %v", group, name, err))
					}
					continue
				}
				e.keys = append(e.keys, k)
				if shifted, ok := otherShiftedForm(k); ok {
					e.keys = append(e.keys, shifted)
				}
			}
			entries = append(entries, e)
		}
	}
	if !found {
		return []string{"the file has neither a [filemanager] nor a [panel] group, so no key was changed"}, nil
	}

	next := &Map{bindings: slices.Clone(m.bindings)}
	// First everything that takes keys away, then what gives keys, so that
	// a key the file gives to an action we have always ends up with it.
	for _, e := range entries {
		if e.action != None {
			next.Unbind(e.action)
			continue
		}
		for _, k := range e.keys {
			next.Bind(k, None)
		}
	}
	for _, e := range entries {
		for _, k := range e.keys {
			if e.action != None {
				next.Bind(k, e.action)
			}
		}
	}
	*m = *next
	return problems, nil
}

// otherShiftedForm returns the other way a terminal may report Shift with a
// function key: F11 to F20 for Shift with F1 to F10, and the reverse.
func otherShiftedForm(k tty.Key) (tty.Key, bool) {
	switch n := k.Function(); {
	case k.Mod == 0 && n >= 11 && n <= 20:
		return tty.F(n - 10).With(tty.Shift), true
	case k.Mod == tty.Shift && n >= 1 && n <= 10:
		return tty.F(n + 10), true
	}
	return tty.Key{}, false
}
