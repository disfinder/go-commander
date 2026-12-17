// Part of go-commander.
// SPDX-License-Identifier: GPL-3.0-or-later

package text

import (
	"strings"
	"testing"
)

func TestClean(t *testing.T) {
	bad := string([]byte{'a', 0xff, 'b'})
	tests := []struct{ name, in, want string }{
		{"plain text is unchanged", "hello, world", "hello, world"},
		{"wide and accented text is unchanged", "naïve 世界", "naïve 世界"},
		{"control characters become question marks", "a\tb\nc" + string(rune(1)) + "d", "a?b?c?d"},
		{"an invalid byte becomes the replacement character", bad, "a" + string(rune(0xFFFD)) + "b"},
		{"a direction override becomes a question mark", "a" + string(rune(0x202E)) + "b", "a?b"},
		{"empty", "", ""},
	}
	for _, tt := range tests {
		if got := Clean(tt.in); got != tt.want {
			t.Errorf("%s: Clean(%q) = %q, want %q", tt.name, tt.in, got, tt.want)
		}
	}
}

func TestTruncate(t *testing.T) {
	tests := []struct {
		in    string
		width int
		want  string
	}{
		{"hello", 10, "hello"},
		{"hello", 5, "hello"},
		{"hello world", 8, "hello w…"},
		{"hello", 1, "…"},
		{"hello", 0, ""},
		{"hello", -3, ""},
		{"", 4, ""},
		{"世界你好", 5, "世界…"}, // a wide character that does not fit is dropped whole
		{"世界你好", 4, "世…"},
		{"世界", 4, "世界"},
	}
	for _, tt := range tests {
		got := Truncate(tt.in, tt.width)
		if got != tt.want {
			t.Errorf("Truncate(%q, %d) = %q, want %q", tt.in, tt.width, got, tt.want)
		}
		if tt.width >= 0 && Width(got) > tt.width {
			t.Errorf("Truncate(%q, %d) is %d columns wide", tt.in, tt.width, Width(got))
		}
	}
}

func TestTruncateMiddle(t *testing.T) {
	tests := []struct {
		in    string
		width int
		want  string
	}{
		{"report.txt", 20, "report.txt"},
		{"report.txt", 10, "report.txt"},
		{"verylongname.txt", 10, "veryl….txt"},
		{"verylongname.txt", 9, "very….txt"},
		{"abcdefgh", 5, "ab…gh"},
		{"abcdefgh", 4, "ab…h"},
		{"abcdefgh", 2, "a…"},
		{"abcdefgh", 1, "…"},
		{"abcdefgh", 0, ""},
		{"世界你好世界", 7, "世界…界"},
	}
	for _, tt := range tests {
		got := TruncateMiddle(tt.in, tt.width)
		if got != tt.want {
			t.Errorf("TruncateMiddle(%q, %d) = %q, want %q", tt.in, tt.width, got, tt.want)
		}
		if Width(got) > max(tt.width, 0) {
			t.Errorf("TruncateMiddle(%q, %d) is %d columns wide", tt.in, tt.width, Width(got))
		}
	}
}

func TestPad(t *testing.T) {
	tests := []struct {
		name  string
		fn    func(string, int) string
		in    string
		width int
		want  string
	}{
		{"PadRight pads", PadRight, "ab", 5, "ab   "},
		{"PadRight cuts", PadRight, "abcdefgh", 5, "abcd…"},
		{"PadRight exact", PadRight, "abcde", 5, "abcde"},
		{"PadRight wide", PadRight, "世界", 5, "世界 "},
		{"PadRight zero", PadRight, "ab", 0, ""},
		{"PadLeft pads", PadLeft, "42", 5, "   42"},
		{"PadLeft cuts", PadLeft, "123456789", 5, "1234…"},
		{"Center pads, extra space on the right", Center, "ab", 5, " ab  "},
		{"Center even", Center, "ab", 6, "  ab  "},
		{"Center cuts", Center, "abcdefgh", 5, "abcd…"},
	}
	for _, tt := range tests {
		got := tt.fn(tt.in, tt.width)
		if got != tt.want {
			t.Errorf("%s: got %q, want %q", tt.name, got, tt.want)
		}
		if Width(got) != max(tt.width, 0) {
			t.Errorf("%s: result is %d columns wide, want exactly %d", tt.name, Width(got), tt.width)
		}
	}
}

// The padding functions promise an exact width whatever the input.
func FuzzPadExactWidth(f *testing.F) {
	for _, seed := range []string{"", "abc", "世界", "a\tb", "naïve", strings.Repeat("x", 50)} {
		f.Add(seed, 7)
	}
	f.Fuzz(func(t *testing.T, s string, width int) {
		if width < 0 || width > 60 {
			t.Skip()
		}
		for name, fn := range map[string]func(string, int) string{
			"PadRight": PadRight, "PadLeft": PadLeft, "Center": Center,
		} {
			if got := fn(s, width); Width(got) != width {
				t.Fatalf("%s(%q, %d) = %q is %d columns wide", name, s, width, got, Width(got))
			}
		}
		if got := TruncateMiddle(s, width); Width(got) > width {
			t.Fatalf("TruncateMiddle(%q, %d) = %q is %d columns wide", s, width, got, Width(got))
		}
	})
}

func TestTruncateLeft(t *testing.T) {
	wide := string(rune(0x4e16))
	tests := []struct {
		in    string
		width int
		want  string
	}{
		{"/usr/local/share", 16, "/usr/local/share"},
		{"/usr/local/share", 20, "/usr/local/share"},
		{"/usr/local/share", 15, Ellipsis + "sr/local/share"},
		{"/usr/local/share", 7, Ellipsis + "/share"},
		{"/usr/local/share", 2, Ellipsis + "e"},
		{"/usr/local/share", 1, Ellipsis},
		{"/usr/local/share", 0, ""},
		{"/usr/local/share", -3, ""},
		{"", 5, ""},
		{"a" + wide + wide, 4, Ellipsis + wide}, // half a wide character is not shown
		{"a" + wide + wide, 5, "a" + wide + wide},
		{"ab\x01cd", 4, Ellipsis + "?cd"},
	}
	for _, tt := range tests {
		got := TruncateLeft(tt.in, tt.width)
		if got != tt.want {
			t.Errorf("TruncateLeft(%q, %d) = %q, want %q", tt.in, tt.width, got, tt.want)
		}
		if w := Width(got); w > max(tt.width, 0) {
			t.Errorf("TruncateLeft(%q, %d) is %d columns wide", tt.in, tt.width, w)
		}
	}
}

// eastAsian switches to the widths that terminals set up for Chinese,
// Japanese or Korean use, for the length of a test. There the characters of
// "ambiguous" width are two columns wide, and those include the ellipsis and
// the characters that frames are drawn with.
func eastAsian(t *testing.T) {
	t.Helper()
	before := EastAsianWidth()
	UseEastAsianWidth(true)
	t.Cleanup(func() { UseEastAsianWidth(before) })
}

func TestEastAsianWidthSwitch(t *testing.T) {
	if EastAsianWidth() {
		t.Skip("the test run itself uses East Asian widths")
	}
	if Width(Ellipsis) != 1 || Width("─") != 1 {
		t.Fatalf("by default the ellipsis and a line character are one column wide")
	}
	eastAsian(t)
	if Width(Ellipsis) != 2 || Width("─") != 2 || Width("a") != 1 {
		t.Errorf("with East Asian widths: ellipsis %d, line %d, letter %d; want 2, 2, 1", Width(Ellipsis), Width("─"), Width("a"))
	}
}

// Text that is cut must fit, whatever the width of the mark that says so.
func TestCuttingFitsWithAWideEllipsis(t *testing.T) {
	eastAsian(t)
	texts := []string{"", "a", "abcdefghij", "verylongname.txt", "/usr/local/share/doc", "世界世界世界", "a世b界c", "x.tar.gz"}
	for _, s := range texts {
		for width := -1; width <= 12; width++ {
			for name, cut := range map[string]func(string, int) string{
				"Truncate": Truncate, "TruncateMiddle": TruncateMiddle, "TruncateLeft": TruncateLeft,
			} {
				got := cut(s, width)
				if w := Width(got); w > max(width, 0) {
					t.Errorf("%s(%q, %d) = %q, which is %d columns wide", name, s, width, got, w)
				}
				if Width(s) <= width && got != s {
					t.Errorf("%s(%q, %d) = %q: text that fits must stay as it is", name, s, width, got)
				}
			}
			for name, pad := range map[string]func(string, int) string{"PadRight": PadRight, "PadLeft": PadLeft, "Center": Center} {
				if got := pad(s, width); Width(got) != max(width, 0) {
					t.Errorf("%s(%q, %d) = %q, which is %d columns wide", name, s, width, got, Width(got))
				}
			}
		}
	}
	// Where there is room for it, the mark is still there.
	if got := Truncate("abcdefghij", 6); got != "abcd"+Ellipsis {
		t.Errorf("Truncate = %q", got)
	}
	if got := TruncateLeft("abcdefghij", 6); got != Ellipsis+"ghij" {
		t.Errorf("TruncateLeft = %q", got)
	}
	// Where there is not, the text is cut without one.
	if got := Truncate("abcdefghij", 1); got != "a" {
		t.Errorf("Truncate to one column = %q, want the first letter", got)
	}
}
