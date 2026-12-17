// Part of go-commander.
// SPDX-License-Identifier: GPL-3.0-or-later

package tty

import (
	"fmt"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"
)

// Key is one key press: a base key and the modifiers held with it. Keys are
// comparable, so they can be used as map keys and compared with ==.
//
// Keys are kept in one normal form (see Normalize), so that a key typed on the
// keyboard and the same key read from a keymap file are equal.
type Key struct {
	Code Code
	Mod  Mod
}

// Code is the base key: a Unicode character (a positive value) or one of the
// named keys below (negative values). Zero is no key.
type Code rune

// Named keys.
const (
	KeyEnter Code = -(iota + 1)
	KeyTab
	KeyEsc
	KeyBackspace
	KeyInsert
	KeyDelete
	KeyHome
	KeyEnd
	KeyPageUp
	KeyPageDown
	KeyUp
	KeyDown
	KeyLeft
	KeyRight
	KeyF1 // F2 to F24 follow: F(n) gives function key n
)

// KeyF24 is the last function key.
const KeyF24 = KeyF1 - 23

// Mod is a set of modifier keys.
type Mod uint8

// Modifiers.
const (
	Shift Mod = 1 << iota
	Alt
	Ctrl
)

// Char returns the key for a character.
func Char(r rune) Key { return Key{Code: Code(r)} }

// Named returns the key for a named key such as KeyEnter.
func Named(c Code) Key { return Key{Code: c} }

// CtrlKey returns Ctrl plus a character. The case of a letter does not matter.
func CtrlKey(r rune) Key { return Normalize(Key{Code: Code(r), Mod: Ctrl}) }

// AltKey returns Alt plus a character.
func AltKey(r rune) Key { return Key{Code: Code(r), Mod: Alt} }

// F returns function key n (1 to 24), or the zero Key for any other n.
func F(n int) Key {
	if n < 1 || n > 24 {
		return Key{}
	}
	return Key{Code: KeyF1 - Code(n-1)}
}

// With returns the key with more modifiers held.
func (k Key) With(m Mod) Key {
	k.Mod |= m
	return k
}

// Rune returns the character a key types. ok is false for named keys and for
// characters pressed together with Ctrl or Alt, which type nothing.
func (k Key) Rune() (r rune, ok bool) {
	if k.Code <= 0 || k.Mod&(Ctrl|Alt) != 0 {
		return 0, false
	}
	return rune(k.Code), true
}

// Function returns n if the key is function key n, with or without
// modifiers, and 0 if it is another key.
func (k Key) Function() int { return fnumber(k.Code) }

// fnumber returns n for function key n, or 0 if c is not a function key.
func fnumber(c Code) int {
	if c > KeyF1 || c < KeyF24 {
		return 0
	}
	return int(KeyF1-c) + 1
}

func isLower(c Code) bool { return c >= 'a' && c <= 'z' }
func isUpper(c Code) bool { return c >= 'A' && c <= 'Z' }

// Normalize returns the normal form of a key:
//
//   - Ctrl plus a letter holds the small letter (Ctrl-T and Ctrl-t are one key).
//   - Shift plus a letter is the capital letter, with no Shift left over, so
//     Alt-Shift-h is Alt plus "H".
//   - Shift plus any other character is just that character, because the
//     character already is what Shift produced.
//
// Named keys keep their modifiers as they are.
func Normalize(k Key) Key {
	switch {
	case k.Code <= 0:
		// a named key, or no key
	case k.Mod&Ctrl != 0:
		if isUpper(k.Code) {
			k.Code += 'a' - 'A'
		}
	case k.Mod&Shift != 0:
		if isLower(k.Code) {
			k.Code -= 'a' - 'A'
		}
		k.Mod &^= Shift
	}
	return k
}

// namedKeys lists the named keys with the name shown to the user and the
// words accepted in key names. The first word is the one String writes.
var namedKeys = []struct {
	code  Code
	words []string
}{
	{KeyEnter, []string{"Enter", "return"}},
	{KeyTab, []string{"Tab"}},
	{KeyEsc, []string{"Esc", "escape"}},
	{KeyBackspace, []string{"Backspace", "bs"}},
	{KeyInsert, []string{"Ins", "insert"}},
	{KeyDelete, []string{"Del", "delete"}},
	{KeyHome, []string{"Home"}},
	{KeyEnd, []string{"End"}},
	{KeyPageUp, []string{"PgUp", "pageup"}},
	{KeyPageDown, []string{"PgDn", "pagedown"}},
	{KeyUp, []string{"Up"}},
	{KeyDown, []string{"Down"}},
	{KeyLeft, []string{"Left"}},
	{KeyRight, []string{"Right"}},
}

// charWords gives the words that stand for characters in key names. A key name
// uses "-" and "+" to join its parts, and a keymap file uses ";" and blanks to
// separate key names, so these characters, and others that are awkward in a
// configuration file, have names.
var charWords = map[string]rune{
	"space":       ' ',
	"plus":        '+',
	"minus":       '-',
	"asterisk":    '*',
	"slash":       '/',
	"backslash":   '\\',
	"dot":         '.',
	"comma":       ',',
	"colon":       ':',
	"semicolon":   ';',
	"question":    '?',
	"exclamation": '!',
	"equal":       '=',
	"lt":          '<',
	"gt":          '>',
	"apostrophe":  '\'',
	"quote":       '"',
	"backtick":    '`',
	"tilde":       '~',
	"pipe":        '|',
	"at":          '@',
	"hash":        '#',
	"dollar":      '$',
	"percent":     '%',
	"caret":       '^',
	"ampersand":   '&',
	"underscore":  '_',
	"lparen":      '(',
	"rparen":      ')',
	"lbracket":    '[',
	"rbracket":    ']',
	"lbrace":      '{',
	"rbrace":      '}',
}

// compatWords are further spellings, accepted only so that keymap files
// written for Midnight Commander can be read. go-commander never writes them.
// Keypad keys are treated as the ordinary keys they duplicate.
var compatWords = map[string]Key{
	"quota":        Char('"'),
	"prime":        Char('`'),
	"tilda":        Char('~'),
	"number":       Char('#'),
	"underline":    Char('_'),
	"lparenthesis": Char('('),
	"rparenthesis": Char(')'),
	"kpplus":       Char('+'),
	"kpminus":      Char('-'),
	"kpasterisk":   Char('*'),
	"kpslash":      Char('/'),
	"kpenter":      Named(KeyEnter),
	"kpinsert":     Named(KeyInsert),
	"kpdelete":     Named(KeyDelete),
	"kphome":       Named(KeyHome),
	"kpend":        Named(KeyEnd),
	"kpppage":      Named(KeyPageUp),
	"kpnpage":      Named(KeyPageDown),
	"kpup":         Named(KeyUp),
	"kpdown":       Named(KeyDown),
	"kpleft":       Named(KeyLeft),
	"kpright":      Named(KeyRight),

	// The corners of the number pad, by the names terminal descriptions
	// give them. Its middle key, "b2", has no counterpart.
	"a1": Named(KeyHome),
	"a3": Named(KeyPageUp),
	"c1": Named(KeyEnd),
	"c3": Named(KeyPageDown),
}

var modWords = map[string]Mod{
	"shift":   Shift,
	"alt":     Alt,
	"meta":    Alt,
	"ctrl":    Ctrl,
	"control": Ctrl,
}

// keyWords maps the lower-case words for named keys to their codes.
var keyWords = func() map[string]Code {
	m := make(map[string]Code)
	for _, nk := range namedKeys {
		for _, w := range nk.words {
			m[strings.ToLower(w)] = nk.code
		}
	}
	return m
}()

// ParseKey reads a key name such as "f5", "ctrl-t", "alt-enter" or "shift-up":
// zero or more modifiers (ctrl, alt, shift), then one key, joined by "-" or
// "+". The key is a single character, a word for a named key (enter, tab, esc,
// pgup, ...), a word for a character (space, plus, minus, ...), or f1 to f24.
// Upper and lower case are the same, except for a character standing alone.
//
// A name that cannot be understood is an error; it is never silently ignored.
func ParseKey(name string) (Key, error) {
	trimmed := strings.TrimSpace(name)
	if trimmed == "" {
		return Key{}, fmt.Errorf("empty key name")
	}
	if r, size := utf8.DecodeRuneInString(trimmed); size == len(trimmed) && r != utf8.RuneError {
		if unicode.IsControl(r) {
			return Key{}, fmt.Errorf("key name %q is a control character; write it as ctrl and a letter", name)
		}
		return Char(r), nil
	}

	words := strings.FieldsFunc(trimmed, func(r rune) bool { return r == '-' || r == '+' })
	if len(words) == 0 || strings.HasSuffix(trimmed, "-") || strings.HasSuffix(trimmed, "+") {
		return Key{}, fmt.Errorf("key name %q does not end in a key", name)
	}

	var k Key
	for _, w := range words[:len(words)-1] {
		m, ok := modWords[strings.ToLower(w)]
		if !ok {
			return Key{}, fmt.Errorf("key name %q: %q is not a modifier (ctrl, alt, shift)", name, w)
		}
		if k.Mod&m != 0 {
			return Key{}, fmt.Errorf("key name %q: %q is given twice", name, w)
		}
		k.Mod |= m
	}

	last := words[len(words)-1]
	word := strings.ToLower(last)
	switch r, size := utf8.DecodeRuneInString(last); {
	case modWords[word] != 0:
		return Key{}, fmt.Errorf("key name %q has modifiers but no key", name)
	case size == len(last) && r != utf8.RuneError && unicode.IsControl(r):
		return Key{}, fmt.Errorf("key name %q holds a control character", name)
	case size == len(last) && r != utf8.RuneError:
		// With a modifier the case of a letter is not significant.
		if k.Mod != 0 && isUpper(Code(r)) {
			r += 'a' - 'A'
		}
		k.Code = Code(r)
	case word == "backtab":
		k.Code = KeyTab
		k.Mod |= Shift
	case keyWords[word] != 0:
		k.Code = keyWords[word]
	case charWords[word] != 0:
		k.Code = Code(charWords[word])
	case compatWords[word] != (Key{}):
		k.Code = compatWords[word].Code
	case word[0] == 'f':
		n, err := strconv.Atoi(word[1:])
		if err != nil || F(n) == (Key{}) {
			return Key{}, fmt.Errorf("key name %q: unknown key %q", name, last)
		}
		k.Code = F(n).Code
	default:
		return Key{}, fmt.Errorf("key name %q: unknown key %q", name, last)
	}
	return Normalize(k), nil
}

// String returns the key as it is shown to the user, for example "F5",
// "Ctrl-T", "Alt-Enter" or "Shift-Up". ParseKey reads the result back.
func (k Key) String() string {
	if k.Code == 0 {
		return ""
	}
	var b strings.Builder
	if k.Mod&Ctrl != 0 {
		b.WriteString("Ctrl-")
	}
	if k.Mod&Alt != 0 {
		b.WriteString("Alt-")
	}
	if k.Mod&Shift != 0 {
		b.WriteString("Shift-")
	}

	modified := k.Mod != 0
	switch c := k.Code; {
	case fnumber(c) != 0:
		b.WriteString("F" + strconv.Itoa(fnumber(c)))
	case c < 0:
		for _, nk := range namedKeys {
			if nk.code == c {
				b.WriteString(nk.words[0])
			}
		}
	case c == ' ':
		b.WriteString("Space")
	case modified && c == '-':
		b.WriteString("Minus") // "-" joins the parts of a key name
	case modified && c == '+':
		b.WriteString("Plus")
	case modified && isUpper(c):
		// A capital with Ctrl or Alt was typed with Shift.
		b.WriteString("Shift-")
		b.WriteRune(rune(c))
	case modified && isLower(c):
		b.WriteRune(rune(c - ('a' - 'A')))
	default:
		b.WriteRune(rune(c))
	}
	return b.String()
}
