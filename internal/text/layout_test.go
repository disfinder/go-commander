// Part of go-commander.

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
