// Part of go-commander.
// SPDX-License-Identifier: GPL-3.0-or-later

package keys

import (
	"os"
	"reflect"
	"strings"
	"testing"

	"github.com/disfinder/go-commander/internal/tty"
)

// testKeymap is a keymap file in the format of Midnight Commander, written
// for this test.
const testKeymap = `
# a keymap for testing
[filemanager]
ChangePanel = tab; ctrl-i
View = f3
Copy = f5; ctrl-y
Quit = f10; q
Reread = ctrl-r
Swap = alt-u
ShowHidden = alt-dot
Select = kpplus
Unselect = kpminus; alt-minus
SelectInvert = kpasterisk
Help = f1
Shell = ctrl-o
Find = left

[filemanager:xmap]
Copy = c

[panel]
Mark = insert; ctrl-t
Up = up; ctrl-p
Down = down; ctrl-n
Top = alt-lt; home
Bottom = alt-gt; end
CdChild = ctrl-pgdn
CdParent = ctrl-pgup
Enter = enter
Search = ctrl-s
MoveSingle = f16

[editor]
Up = k
`

func applied(t *testing.T, text string) (*Map, []string) {
	t.Helper()
	m := Default()
	problems, err := m.ApplyKeymap([]byte(text))
	if err != nil {
		t.Fatal(err)
	}
	return m, problems
}

func TestApplyKeymap(t *testing.T) {
	m, problems := applied(t, testKeymap)
	if len(problems) != 0 {
		t.Errorf("problems: %q", problems)
	}

	keysOf := map[Action][]tty.Key{
		// What the file names has the keys the file gives it, and no others.
		SwitchPanel:   {tty.Named(tty.KeyTab), tty.CtrlKey('i')},
		View:          {tty.F(3)},
		Copy:          {tty.F(5), tty.CtrlKey('y')},
		Quit:          {tty.F(10), tty.Char('q')},
		Reload:        {tty.CtrlKey('r')},
		SwapPanels:    {tty.AltKey('u')},
		ToggleHidden:  {tty.AltKey('.')},
		MarkPattern:   {tty.Char('+')},
		UnmarkPattern: {tty.Char('-'), tty.AltKey('-')},
		InvertMarks:   {tty.Char('*')},
		ToggleMark:    {tty.Named(tty.KeyInsert), tty.CtrlKey('t')},
		CursorUp:      {tty.Named(tty.KeyUp), tty.CtrlKey('p')},
		CursorDown:    {tty.Named(tty.KeyDown), tty.CtrlKey('n')},
		First:         {tty.AltKey('<'), tty.Named(tty.KeyHome)},
		Last:          {tty.AltKey('>'), tty.Named(tty.KeyEnd)},
		// Two names in the file can stand for one action here.
		Open:   {tty.Named(tty.KeyPageDown).With(tty.Ctrl), tty.Named(tty.KeyEnter)},
		Parent: {tty.Named(tty.KeyPageUp).With(tty.Ctrl)},

		// What the file does not name keeps its built-in keys.
		Edit:     {tty.F(4)},
		Move:     {tty.F(6)},
		MakeDir:  {tty.F(7)},
		Delete:   {tty.F(8)},
		PageUp:   {tty.Named(tty.KeyPageUp)},
		PageDown: {tty.Named(tty.KeyPageDown)},
		Redraw:   {tty.CtrlKey('l')},
	}
	for action, want := range keysOf {
		if got := m.Keys(action); !reflect.DeepEqual(got, want) {
			t.Errorf("%v has the keys %v, want %v", action, got, want)
		}
	}

	// A key the file gives to something go-commander does not have does
	// nothing, rather than what it did before: here the left arrow.
	for _, k := range []tty.Key{tty.Named(tty.KeyLeft), tty.F(1), tty.CtrlKey('o'), tty.CtrlKey('s'), tty.F(16), tty.F(6).With(tty.Shift)} {
		if got := m.Lookup(k); got != None {
			t.Errorf("%v is bound to %v, want it free", k, got)
		}
	}
	// Other groups of the file are about other screens.
	if m.Lookup(tty.Char('c')) != None || m.Lookup(tty.Char('k')) != None {
		t.Errorf("keys from groups that do not belong to the file panels were bound")
	}
	// An action the file names loses all its built-in keys, also the ones
	// the file says nothing about: here the right arrow, which opened.
	if got := m.Lookup(tty.Named(tty.KeyRight)); got != None {
		t.Errorf("the right arrow is bound to %v, want it free", got)
	}
}

func TestApplyKeymapShiftedFunctionKeys(t *testing.T) {
	// Terminals report Shift with F1 to F10 as F11 to F20, and that is how
	// such keys are written in these files. Both forms are bound.
	m, problems := applied(t, "[filemanager]\nCopy = f15\nMove = shift-f6\nView = f13; f3\n")
	if len(problems) != 0 {
		t.Errorf("problems: %q", problems)
	}
	if want := []tty.Key{tty.F(15), tty.F(5).With(tty.Shift)}; !reflect.DeepEqual(m.Keys(Copy), want) {
		t.Errorf("Copy has the keys %v, want %v", m.Keys(Copy), want)
	}
	if want := []tty.Key{tty.F(6).With(tty.Shift), tty.F(16)}; !reflect.DeepEqual(m.Keys(Move), want) {
		t.Errorf("Move has the keys %v, want %v", m.Keys(Move), want)
	}
	if want := []tty.Key{tty.F(13), tty.F(3).With(tty.Shift), tty.F(3)}; !reflect.DeepEqual(m.Keys(View), want) {
		t.Errorf("View has the keys %v, want %v", m.Keys(View), want)
	}
}

func TestApplyKeymapReportsKeysItCannotRead(t *testing.T) {
	m, problems := applied(t, "[filemanager]\nCopy = f5; hyper-x; ; f99\nShell = no-such-key\n[panel]\nMark = ctrl-t; ctrl-x i\n")
	want := []string{
		`[filemanager] Copy: key name "hyper-x": "hyper" is not a modifier (ctrl, alt, shift)`,
		`[filemanager] Copy: key name "f99": unknown key "f99"`,
		`[panel] Mark: key name "ctrl-x i": unknown key "x i"`,
	}
	if !reflect.DeepEqual(problems, want) {
		t.Errorf("problems:\n  %s\nwant:\n  %s", strings.Join(problems, "\n  "), strings.Join(want, "\n  "))
	}
	// The keys that could be read are bound all the same.
	if !reflect.DeepEqual(m.Keys(Copy), []tty.Key{tty.F(5)}) || !reflect.DeepEqual(m.Keys(ToggleMark), []tty.Key{tty.CtrlKey('t')}) {
		t.Errorf("Copy: %v, ToggleMark: %v", m.Keys(Copy), m.Keys(ToggleMark))
	}
}

func TestApplyKeymapActionWithoutKeys(t *testing.T) {
	// An action that is given no key has none: that is how a key is taken
	// away from it.
	m, _ := applied(t, "[filemanager]\nDelete =\n")
	if len(m.Keys(Delete)) != 0 || m.Lookup(tty.F(8)) != None {
		t.Errorf("Delete still has keys: %v", m.Keys(Delete))
	}
}

func TestApplyKeymapLaterKeyWins(t *testing.T) {
	m, _ := applied(t, "[filemanager]\nCopy = f5\nMove = f5\n")
	if m.Lookup(tty.F(5)) != Move || len(m.Keys(Copy)) != 0 {
		t.Errorf("F5 does %v; Copy has %v", m.Lookup(tty.F(5)), m.Keys(Copy))
	}
}

func TestApplyKeymapErrors(t *testing.T) {
	m := Default()
	if _, err := m.ApplyKeymap([]byte("Copy = f5\n")); err == nil || !strings.Contains(err.Error(), "line 1") {
		t.Errorf("a file that is not a key file: error %v", err)
	}
	if !reflect.DeepEqual(m.Keys(Copy), []tty.Key{tty.F(5)}) || m.Lookup(tty.F(10)) != Quit {
		t.Errorf("a file that could not be read changed the map")
	}

	// A file without the groups of the file panels changes nothing, and
	// that is worth telling: it is probably not a keymap at all.
	problems, err := m.ApplyKeymap([]byte("[core]\nselected = black;cyan\n"))
	if err != nil || len(problems) != 1 || !strings.Contains(problems[0], "[filemanager]") {
		t.Errorf("problems %q, error %v", problems, err)
	}
}

// Keymaps that people have must load. This test reads the keymaps of a
// Midnight Commander that is installed on this machine; without one it is
// skipped.
func TestApplyKeymapReadsInstalledKeymaps(t *testing.T) {
	read := 0
	for _, dir := range []string{"/etc/mc", "/usr/share/mc", "/usr/local/etc/mc", "/opt/homebrew/etc/mc", "/opt/local/etc/mc"} {
		for _, name := range []string{"mc.default.keymap", "mc.emacs.keymap", "mc.vim.keymap"} {
			data, err := os.ReadFile(dir + "/" + name)
			if err != nil {
				continue
			}
			read++
			m := Default()
			problems, err := m.ApplyKeymap(data)
			if err != nil {
				t.Errorf("%s: %v", name, err)
				continue
			}
			for _, p := range problems {
				t.Errorf("%s: %s", name, p)
			}
			// Whatever the keymap, the program must stay usable.
			for _, action := range []Action{Quit, Copy, Move, Delete, MakeDir, View, Edit, SwitchPanel, CursorUp, CursorDown, Open, ToggleMark} {
				if len(m.Keys(action)) == 0 {
					t.Errorf("%s leaves %v without a key", name, action)
				}
			}
		}
	}
	if read == 0 {
		t.Skip("no Midnight Commander keymaps are installed here")
	}
	t.Logf("%d installed keymaps read", read)
}

// No file, however broken, may do worse than be refused, and a map is never
// left half changed.
func FuzzApplyKeymap(f *testing.F) {
	f.Add(testKeymap)
	f.Add("[panel]\nUp = ;;; up ; f13 ; shift-f3\nDown =\n[filemanager]\nQuit = \\;\n")
	f.Fuzz(func(t *testing.T, text string) {
		m := Default()
		before := len(m.bindings)
		_, err := m.ApplyKeymap([]byte(text))
		if err != nil && len(m.bindings) != before {
			t.Fatalf("a file that was refused changed the map")
		}
		seen := map[tty.Key]bool{}
		for _, b := range m.bindings {
			if seen[b.key] || b.action <= None || b.action >= numActions || b.key != tty.Normalize(b.key) {
				t.Fatalf("bad binding %v -> %v", b.key, b.action)
			}
			seen[b.key] = true
		}
	})
}
