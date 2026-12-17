// Part of go-commander.
// SPDX-License-Identifier: GPL-3.0-or-later

package keyfile

import (
	"reflect"
	"strings"
	"testing"
)

const sample = `
# A comment, and a blank line above it.
[look]
    title = My theme
  accent=yellow;blue
  frame = ;gray
dim  =   gray;  ;  bold
trailing = red;
empty =
spaced = \sboth sides\s
path = C:\\temp\tdir

[options]
enabled = true
quiet = No
count = 42
negative = -7
junk = maybe

[look]
accent = white;red
late = yes
`

func mustParse(t *testing.T, data string) *File {
	t.Helper()
	f, err := Parse([]byte(data))
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	return f
}

func TestGroupsAndKeys(t *testing.T) {
	f := mustParse(t, sample)
	if got, want := f.Groups(), []string{"look", "options"}; !reflect.DeepEqual(got, want) {
		t.Errorf("Groups() = %q, want %q", got, want)
	}
	// A group that appears twice is one group; a key given twice is listed
	// once, where it first stood, and holds its last value.
	wantKeys := []string{"title", "accent", "frame", "dim", "trailing", "empty", "spaced", "path", "late"}
	if got := f.Keys("look"); !reflect.DeepEqual(got, wantKeys) {
		t.Errorf("Keys(look) = %q, want %q", got, wantKeys)
	}
	if got := f.Keys("nosuch"); got != nil {
		t.Errorf("Keys of a missing group = %q", got)
	}
	if !f.Has("look", "title") || f.Has("look", "nosuch") || f.Has("nosuch", "title") {
		t.Errorf("Has is wrong")
	}
}

func TestString(t *testing.T) {
	f := mustParse(t, sample)
	tests := []struct {
		group, key, want string
		ok               bool
	}{
		{"look", "title", "My theme", true},
		{"look", "accent", "white;red", true}, // the later value wins
		{"look", "empty", "", true},
		{"look", "spaced", " both sides ", true},
		{"look", "path", `C:\temp` + "\tdir", true},
		{"look", "nosuch", "", false},
		{"nosuch", "title", "", false},
	}
	for _, tt := range tests {
		got, ok := f.String(tt.group, tt.key)
		if got != tt.want || ok != tt.ok {
			t.Errorf("String(%s, %s) = %q, %v; want %q, %v", tt.group, tt.key, got, ok, tt.want, tt.ok)
		}
	}
}

func TestList(t *testing.T) {
	f := mustParse(t, sample)
	tests := []struct {
		key  string
		want []string
	}{
		{"accent", []string{"white", "red"}},
		{"frame", []string{"", "gray"}},       // an empty first piece is kept
		{"dim", []string{"gray", "", "bold"}}, // pieces are trimmed
		{"trailing", []string{"red"}},         // a separator at the end adds nothing
		{"empty", []string{}},
		{"title", []string{"My theme"}},
	}
	for _, tt := range tests {
		got, ok := f.List("look", tt.key)
		if !ok || !reflect.DeepEqual(got, tt.want) {
			t.Errorf("List(look, %s) = %q, %v; want %q", tt.key, got, ok, tt.want)
		}
	}
	if got, ok := f.List("look", "nosuch"); ok || got != nil {
		t.Errorf("List of a missing key = %q, %v", got, ok)
	}

	g := mustParse(t, "[g]\nk = "+`a\;b ; c\sd ;`+"\n")
	if got, _ := g.List("g", "k"); !reflect.DeepEqual(got, []string{"a;b", "c d"}) {
		t.Errorf("escapes in a list: %q", got)
	}
}

func TestBoolAndInt(t *testing.T) {
	f := mustParse(t, sample)
	bools := map[string][2]bool{ // key: value, ok
		"enabled": {true, true},
		"quiet":   {false, true},
		"count":   {false, false},
		"junk":    {false, false},
		"nosuch":  {false, false},
	}
	for key, want := range bools {
		if got, ok := f.Bool("options", key); got != want[0] || ok != want[1] {
			t.Errorf("Bool(options, %s) = %v, %v; want %v, %v", key, got, ok, want[0], want[1])
		}
	}
	for _, word := range []string{"true", "TRUE", "yes", "on", "1"} {
		if got, ok := mustParse(t, "[g]\nk="+word+"\n").Bool("g", "k"); !got || !ok {
			t.Errorf("%q should read as true", word)
		}
	}
	for _, word := range []string{"false", "False", "no", "off", "0"} {
		if got, ok := mustParse(t, "[g]\nk="+word+"\n").Bool("g", "k"); got || !ok {
			t.Errorf("%q should read as false", word)
		}
	}

	ints := map[string]struct {
		n  int
		ok bool
	}{
		"count":    {42, true},
		"negative": {-7, true},
		"junk":     {0, false},
		"enabled":  {0, false},
		"nosuch":   {0, false},
	}
	for key, want := range ints {
		if got, ok := f.Int("options", key); got != want.n || ok != want.ok {
			t.Errorf("Int(options, %s) = %d, %v; want %d, %v", key, got, ok, want.n, want.ok)
		}
	}
}

func TestLineEndingsAndEscapes(t *testing.T) {
	f := mustParse(t, "[g]\r\na = 1\r\nb = two\\nlines\r\nc = keep \\x as it is\r\nd = ends in a backslash\\")
	if got, _ := f.String("g", "a"); got != "1" {
		t.Errorf("a = %q", got)
	}
	if got, _ := f.String("g", "b"); got != "two\nlines" {
		t.Errorf("b = %q", got)
	}
	if got, _ := f.String("g", "c"); got != `keep \x as it is` {
		t.Errorf("an unknown escape is kept as written, got %q", got)
	}
	if got, _ := f.String("g", "d"); got != `ends in a backslash\` {
		t.Errorf("d = %q", got)
	}
}

func TestParseErrors(t *testing.T) {
	tests := []struct {
		name, data, wantInError string
	}{
		{"a key before any group", "a = 1\n[g]\n", "line 1"},
		{"a line that is nothing", "[g]\nthis is not a pair\n", "line 2"},
		{"an empty key", "[g]\n\n = 1\n", "line 3"},
		{"an unclosed group", "[g\na = 1\n", "line 1"},
		{"an empty group name", "[]\n", "line 1"},
		{"text after a group", "[g] extra\n", "line 1"},
	}
	for _, tt := range tests {
		f, err := Parse([]byte(tt.data))
		if err == nil {
			t.Errorf("%s: no error", tt.name)
			continue
		}
		if f != nil {
			t.Errorf("%s: a File was returned together with an error", tt.name)
		}
		if !strings.Contains(err.Error(), tt.wantInError) {
			t.Errorf("%s: error %q does not name %s", tt.name, err, tt.wantInError)
		}
	}
}

func TestEmptyInput(t *testing.T) {
	for _, data := range []string{"", "\n\n", "# only a comment\n"} {
		f := mustParse(t, data)
		if len(f.Groups()) != 0 {
			t.Errorf("Parse(%q) has groups %q", data, f.Groups())
		}
	}
	var none *File
	if none.Groups() != nil || none.Has("a", "b") {
		t.Errorf("a nil File must read as empty")
	}
}

// No text, however broken, may do worse than be refused, and what is accepted
// can be read back without surprises.
func FuzzParse(f *testing.F) {
	f.Add("[a]\nb = c;d" + `\;e` + "\n# note\n[a]\nb = 1\n")
	f.Add("[x]\nk = " + `\s \n \q \` + "\n")
	f.Add("[]\n=\n[ a ]\n = \n")
	f.Fuzz(func(t *testing.T, text string) {
		file, err := Parse([]byte(text))
		if err != nil {
			if file != nil {
				t.Fatalf("a file was returned together with the error %v", err)
			}
			return
		}
		for _, g := range file.Groups() {
			for _, k := range file.Keys(g) {
				if !file.Has(g, k) {
					t.Fatalf("group %q lists the key %q but does not have it", g, k)
				}
				value, _ := file.String(g, k)
				pieces, ok := file.List(g, k)
				if !ok || (value == "" && len(pieces) != 0) {
					t.Fatalf("[%s] %s: value %q, pieces %q, %v", g, k, value, pieces, ok)
				}
				file.Bool(g, k)
				file.Int(g, k)
			}
		}
	})
}
