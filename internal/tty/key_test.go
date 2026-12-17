// Part of go-commander.
// SPDX-License-Identifier: GPL-3.0-or-later

package tty

import "testing"

func TestKeyConstructors(t *testing.T) {
	if got := Char('a'); got != (Key{Code: 'a'}) {
		t.Errorf("Char('a') = %+v", got)
	}
	if got := CtrlKey('T'); got != (Key{Code: 't', Mod: Ctrl}) {
		t.Errorf("CtrlKey lower-cases its letter: %+v", got)
	}
	if got := AltKey('h'); got != (Key{Code: 'h', Mod: Alt}) {
		t.Errorf("AltKey('h') = %+v", got)
	}
	if got := Named(KeyUp).With(Shift); got != (Key{Code: KeyUp, Mod: Shift}) {
		t.Errorf("With(Shift) = %+v", got)
	}
	if F(1).Code != KeyF1 || F(12).Code != KeyF1-11 || F(24).Code != KeyF24 {
		t.Errorf("function keys are not consecutive")
	}
	if F(0) != (Key{}) || F(25) != (Key{}) {
		t.Errorf("an impossible function key must be the zero Key")
	}

	// A named key is never mistaken for a character.
	for _, c := range []Code{KeyEnter, KeyTab, KeyEsc, KeyBackspace, KeyUp, KeyF1, KeyF24} {
		if c >= 0 {
			t.Errorf("named key %d collides with characters", c)
		}
	}
}

func TestKeyRune(t *testing.T) {
	tests := []struct {
		key  Key
		want rune
		ok   bool
	}{
		{Char('a'), 'a', true},
		{Char('я'), 'я', true},
		{Char(' '), ' ', true},
		{CtrlKey('a'), 0, false},
		{AltKey('a'), 0, false},
		{Named(KeyEnter), 0, false},
		{F(5), 0, false},
		{Key{}, 0, false},
	}
	for _, tt := range tests {
		if got, ok := tt.key.Rune(); got != tt.want || ok != tt.ok {
			t.Errorf("%v.Rune() = %q, %v; want %q, %v", tt.key, got, ok, tt.want, tt.ok)
		}
	}
}

func TestNormalize(t *testing.T) {
	tests := []struct {
		name string
		in   Key
		want Key
	}{
		{"plain character", Char('a'), Char('a')},
		{"shift on a character is already in the character", Key{Code: 'A', Mod: Shift}, Char('A')},
		{"shift on a lower-case letter makes the capital", Key{Code: 'a', Mod: Shift}, Char('A')},
		{"shift on punctuation is dropped", Key{Code: '?', Mod: Shift}, Char('?')},
		{"ctrl with a capital is ctrl with the small letter", Key{Code: 'T', Mod: Ctrl}, CtrlKey('t')},
		{"alt-shift-letter is alt with the capital", Key{Code: 'h', Mod: Alt | Shift}, Key{Code: 'H', Mod: Alt}},
		{"alt with a capital stays", Key{Code: 'H', Mod: Alt}, Key{Code: 'H', Mod: Alt}},
		{"ctrl-shift-letter keeps shift", Key{Code: 'T', Mod: Ctrl | Shift}, Key{Code: 't', Mod: Ctrl | Shift}},
		{"shift on a named key stays", Named(KeyUp).With(Shift), Named(KeyUp).With(Shift)},
		{"shift-tab stays", Named(KeyTab).With(Shift), Named(KeyTab).With(Shift)},
		{"non-ASCII letters are left alone", Key{Code: 'я', Mod: Ctrl}, Key{Code: 'я', Mod: Ctrl}},
	}
	for _, tt := range tests {
		if got := Normalize(tt.in); got != tt.want {
			t.Errorf("%s: Normalize(%+v) = %+v, want %+v", tt.name, tt.in, got, tt.want)
		}
	}
}

func TestParseKey(t *testing.T) {
	tests := []struct {
		name string
		want Key
	}{
		{"a", Char('a')},
		{"A", Char('A')},
		{"я", Char('я')},
		{"+", Char('+')},
		{"-", Char('-')},
		{"f5", F(5)},
		{"F10", F(10)},
		{"f24", F(24)},
		{"enter", Named(KeyEnter)},
		{"Return", Named(KeyEnter)},
		{"tab", Named(KeyTab)},
		{"esc", Named(KeyEsc)},
		{"escape", Named(KeyEsc)},
		{"backspace", Named(KeyBackspace)},
		{"insert", Named(KeyInsert)},
		{"ins", Named(KeyInsert)},
		{"delete", Named(KeyDelete)},
		{"del", Named(KeyDelete)},
		{"home", Named(KeyHome)},
		{"end", Named(KeyEnd)},
		{"pgup", Named(KeyPageUp)},
		{"pageup", Named(KeyPageUp)},
		{"pgdn", Named(KeyPageDown)},
		{"pagedown", Named(KeyPageDown)},
		{"up", Named(KeyUp)},
		{"down", Named(KeyDown)},
		{"left", Named(KeyLeft)},
		{"right", Named(KeyRight)},
		{"space", Char(' ')},
		{"plus", Char('+')},
		{"minus", Char('-')},
		{"asterisk", Char('*')},
		{"dot", Char('.')},
		{"question", Char('?')},
		{"backslash", Char('\\')},

		{"ctrl-t", CtrlKey('t')},
		{"Ctrl-T", CtrlKey('t')},
		{"control-t", CtrlKey('t')},
		{"ctrl+t", CtrlKey('t')},
		{" ctrl-t ", CtrlKey('t')},
		{"alt-h", AltKey('h')},
		{"meta-h", AltKey('h')},
		{"alt-H", AltKey('h')}, // with a modifier, the case of a letter is not significant
		{"alt-shift-h", Key{Code: 'H', Mod: Alt}},
		{"shift-up", Named(KeyUp).With(Shift)},
		{"ctrl-pgup", Named(KeyPageUp).With(Ctrl)},
		{"alt-enter", Named(KeyEnter).With(Alt)},
		{"ctrl-shift-enter", Named(KeyEnter).With(Ctrl | Shift)},
		{"shift-f3", F(3).With(Shift)},
		{"alt-question", AltKey('?')},
		{"ctrl-backslash", CtrlKey('\\')},
		{"ctrl-space", CtrlKey(' ')},
		{"backtab", Named(KeyTab).With(Shift)},
		{"shift-tab", Named(KeyTab).With(Shift)},
		{"alt-minus", AltKey('-')},

		// Spellings used by keymap files written for Midnight Commander.
		{"tilda", Char('~')},
		{"quota", Char('"')},
		{"prime", Char('`')},
		{"lparenthesis", Char('(')},
		{"kpplus", Char('+')},
		{"kpasterisk", Char('*')},
		{"kpenter", Named(KeyEnter)},
		{"kpppage", Named(KeyPageUp)},
		{"alt-kpminus", AltKey('-')},
	}
	for _, tt := range tests {
		got, err := ParseKey(tt.name)
		if err != nil {
			t.Errorf("ParseKey(%q): %v", tt.name, err)
			continue
		}
		if got != tt.want {
			t.Errorf("ParseKey(%q) = %+v, want %+v", tt.name, got, tt.want)
		}
	}
}

func TestParseKeyErrors(t *testing.T) {
	for _, name := range []string{
		"",
		"   ",
		"ctrl",          // a modifier alone
		"ctrl-",         // nothing after the modifier
		"nosuchkey",     // unknown word
		"ctr-a",         // misspelt modifier
		"ctrl-t-x",      // two keys
		"alt-gt ctrl-e", // two bindings in one name
		"f0",
		"f25",
		"shift-shift-a", // the same modifier twice
	} {
		if k, err := ParseKey(name); err == nil {
			t.Errorf("ParseKey(%q) = %+v, want an error", name, k)
		}
	}
}

func TestKeyString(t *testing.T) {
	tests := []struct {
		key  Key
		want string
	}{
		{Char('a'), "a"},
		{Char('A'), "A"},
		{Char(' '), "Space"},
		{Char('+'), "+"},
		{F(5), "F5"},
		{Named(KeyEnter), "Enter"},
		{Named(KeyEsc), "Esc"},
		{Named(KeyPageUp), "PgUp"},
		{Named(KeyInsert), "Ins"},
		{CtrlKey('t'), "Ctrl-T"},
		{AltKey('h'), "Alt-H"},
		{Key{Code: 'H', Mod: Alt}, "Alt-Shift-H"},
		{Named(KeyUp).With(Shift), "Shift-Up"},
		{Named(KeyEnter).With(Ctrl | Shift), "Ctrl-Shift-Enter"},
		{Named(KeyTab).With(Shift), "Shift-Tab"},
		{F(3).With(Shift), "Shift-F3"},
		{AltKey('?'), "Alt-?"},
		{CtrlKey(' '), "Ctrl-Space"},
		{Key{Code: 'x', Mod: Ctrl | Alt}, "Ctrl-Alt-X"},
		{Key{}, ""},
	}
	for _, tt := range tests {
		if got := tt.key.String(); got != tt.want {
			t.Errorf("%+v.String() = %q, want %q", tt.key, got, tt.want)
		}
	}
}

// What String writes, ParseKey reads back.
func TestKeyStringRoundTrip(t *testing.T) {
	keys := []Key{
		Char('a'), Char('Z'), Char(' '), Char('-'), Char('+'), Char('я'),
		F(1), F(12), F(24), F(3).With(Shift), F(4).With(Ctrl),
		Named(KeyEnter), Named(KeyTab), Named(KeyEsc), Named(KeyBackspace),
		Named(KeyInsert), Named(KeyDelete), Named(KeyHome), Named(KeyEnd),
		Named(KeyPageUp), Named(KeyPageDown), Named(KeyUp), Named(KeyDown), Named(KeyLeft), Named(KeyRight),
		CtrlKey('a'), CtrlKey('\\'), CtrlKey(' '), AltKey('x'), AltKey('?'), AltKey('-'),
		Key{Code: 'H', Mod: Alt}, Key{Code: 'x', Mod: Ctrl | Alt},
		Named(KeyUp).With(Shift), Named(KeyTab).With(Shift), Named(KeyEnter).With(Ctrl | Shift | Alt),
	}
	for _, k := range keys {
		got, err := ParseKey(k.String())
		if err != nil || got != k {
			t.Errorf("round trip of %+v through %q gave %+v, %v", k, k.String(), got, err)
		}
	}
}

func TestKeyFunction(t *testing.T) {
	for n := 1; n <= 24; n++ {
		if got := F(n).Function(); got != n {
			t.Errorf("F(%d).Function() = %d", n, got)
		}
	}
	if got := F(5).With(Shift).Function(); got != 5 {
		t.Errorf("a modifier must not change the number: %d", got)
	}
	for _, k := range []Key{{}, Char('5'), Char('f'), Named(KeyEnter), Named(KeyRight), {Code: KeyF24 - 1}} {
		if got := k.Function(); got != 0 {
			t.Errorf("%v.Function() = %d, want 0", k, got)
		}
	}
}

// The corners of the number pad have names of their own in keymap files
// written for Midnight Commander: the names terminal descriptions give them.
func TestParseKeyNumberPadCorners(t *testing.T) {
	for name, want := range map[string]Key{
		"a1":      Named(KeyHome),
		"a3":      Named(KeyPageUp),
		"c1":      Named(KeyEnd),
		"c3":      Named(KeyPageDown),
		"ctrl-a1": Named(KeyHome).With(Ctrl),
		"A1":      Named(KeyHome),
	} {
		got, err := ParseKey(name)
		if err != nil || got != want {
			t.Errorf("ParseKey(%q) = %v, %v; want %v", name, got, err, want)
		}
	}
	if _, err := ParseKey("b2"); err == nil {
		t.Errorf("the middle of the number pad has no counterpart and must stay unknown")
	}
}

// Whatever name is accepted gives a key whose own name reads back as the
// same key.
func FuzzParseKeyRoundTrip(f *testing.F) {
	for _, seed := range []string{"f5", "ctrl-t", "alt-shift-h", "shift-up", "space", "alt-minus", "kpplus", "a1", "Ctrl+Alt+Del", "-", "é"} {
		f.Add(seed)
	}
	f.Fuzz(func(t *testing.T, name string) {
		k, err := ParseKey(name)
		if err != nil {
			return
		}
		if k == (Key{}) || k != Normalize(k) {
			t.Fatalf("ParseKey(%q) = %#v, which is not a key in normal form", name, k)
		}
		shown := k.String()
		back, err := ParseKey(shown)
		if err != nil || back != k {
			t.Fatalf("ParseKey(%q) = %#v, shown as %q, which reads back as %#v, %v", name, k, shown, back, err)
		}
	})
}
