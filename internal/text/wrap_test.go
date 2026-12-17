// Part of go-commander.
// SPDX-License-Identifier: GPL-3.0-or-later

package text

import (
	"reflect"
	"strings"
	"testing"
)

func TestWrap(t *testing.T) {
	wide := string(rune(0x4e16)) + string(rune(0x754c)) // two double-width characters
	tests := []struct {
		name  string
		in    string
		width int
		want  []string
	}{
		{"fits", "hello world", 11, []string{"hello world"}},
		{"breaks at a blank", "hello world", 10, []string{"hello", "world"}},
		{"exact word width", "hello world", 5, []string{"hello", "world"}},
		{"long word is broken inside", "hello world", 3, []string{"hel", "lo", "wor", "ld"}},
		{"several words per line", "one two three four five", 9, []string{"one two", "three", "four five"}},
		{"blanks inside a line that fits are kept", "  New:      5 bytes  ", 20, []string{"New:      5 bytes"}},
		{"a line that fits exactly is kept", "a   b", 5, []string{"a   b"}},
		{"a line that must be broken is set anew", "one   two   three", 9, []string{"one two", "three"}},
		{"empty text is one empty line", "", 10, []string{""}},
		{"blank text is one empty line", "   ", 10, []string{""}},
		{"newlines start new lines", "one two\nthree", 20, []string{"one two", "three"}},
		{"an empty line is kept", "one\n\ntwo", 20, []string{"one", "", "two"}},
		{"a path has no blanks", "/usr/local/share/doc", 8, []string{"/usr/loc", "al/share", "/doc"}},
		{"wide characters count double", wide + wide, 4, []string{wide, wide}},
		{"a wide character on a width of one", wide, 1, []string{string(rune(0x4e16)), string(rune(0x754c))}},
		{"width zero works like one", "ab", 0, []string{"a", "b"}},
		{"unprintable characters are replaced", "a\x01b", 10, []string{"a?b"}},
		{"tabs are blanks", "one\ttwo", 3, []string{"one", "two"}},
		{"a tab in a line that fits is one blank", "one\ttwo", 10, []string{"one two"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := Wrap(tt.in, tt.width); !reflect.DeepEqual(got, tt.want) {
				t.Errorf("Wrap(%q, %d) = %q, want %q", tt.in, tt.width, got, tt.want)
			}
		})
	}
}

func FuzzWrapInvariants(f *testing.F) {
	f.Add("hello world", 5)
	f.Add("a/very/long/path/without/blanks", 7)
	f.Add("x"+string(rune(0x4e16))+" y\n\nz", 2)
	f.Fuzz(func(t *testing.T, s string, width int) {
		if width < -2 || width > 200 || len(s) > 2000 {
			t.Skip()
		}
		lines := Wrap(s, width)
		if len(lines) == 0 {
			t.Fatalf("Wrap(%q, %d) returned no line", s, width)
		}
		limit := max(width, 1)
		for _, line := range lines {
			if strings.ContainsAny(line, "\n\t") {
				t.Fatalf("Wrap(%q, %d): line %q holds a line break or a tab", s, width, line)
			}
			// One cluster may be wider than the limit (a double-width
			// character on a width of one); a longer line may not.
			if w := Width(line); w > limit {
				if _, _, rest := NextCluster(line); rest != "" {
					t.Fatalf("Wrap(%q, %d): line %q is %d columns wide", s, width, line, w)
				}
			}
			if line != strings.TrimSpace(line) {
				t.Fatalf("Wrap(%q, %d): line %q has blanks at an end", s, width, line)
			}
		}
	})
}
