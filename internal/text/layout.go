// Part of go-commander.
// SPDX-License-Identifier: GPL-3.0-or-later

package text

import (
	"strings"
	"unicode"
	"unicode/utf8"
)

// Ellipsis marks the place where text was cut.
const Ellipsis = "…"

// mark returns the ellipsis and its width, or "" and 0 if there is no room
// for it in width columns. The ellipsis is one column wide on most
// terminals and two on those set up for East Asian text.
func mark(width int) (dots string, w int) {
	if w := Width(Ellipsis); w <= width {
		return Ellipsis, w
	}
	return "", 0
}

// Clean returns s in a form that is safe to draw: every character that a
// terminal would not show as itself is replaced. Control characters and
// invisible formatting characters (such as the ones that reverse the writing
// direction) become "?", and a byte that is not valid UTF-8 becomes U+FFFD.
//
// The zero-width joiner and non-joiner are kept, because they are part of how
// emoji and some scripts are written.
func Clean(s string) string {
	clean := true
	for i := 0; i < len(s) && clean; {
		r, size := utf8.DecodeRuneInString(s[i:])
		clean = !(r == utf8.RuneError && size <= 1) && drawable(r)
		i += size
	}
	if clean {
		return s
	}

	var b strings.Builder
	b.Grow(len(s))
	for i := 0; i < len(s); {
		r, size := utf8.DecodeRuneInString(s[i:])
		switch {
		case r == utf8.RuneError && size <= 1:
			b.WriteRune(utf8.RuneError)
		case drawable(r):
			b.WriteString(s[i : i+size])
		default:
			b.WriteByte('?')
		}
		i += size
	}
	return b.String()
}

// drawable reports whether r can be sent to a terminal as it is.
func drawable(r rune) bool {
	const zwnj, zwj = 0x200C, 0x200D
	return unicode.IsGraphic(r) || unicode.Is(unicode.Co, r) || r == zwnj || r == zwj
}

// take returns the longest prefix of s, cut between clusters, that is at most
// width columns wide, together with its width.
func take(s string, width int) (prefix string, used int) {
	n := 0
	for rest := s; rest != ""; {
		cluster, w, r := NextCluster(rest)
		if used+w > width {
			break
		}
		used += w
		n += len(cluster)
		rest = r
	}
	return s[:n], used
}

// takeEnd returns the longest suffix of s, cut between clusters, that is at
// most width columns wide, together with its width.
func takeEnd(s string, width int) (suffix string, used int) {
	// Clusters can only be found from the front, so collect where each starts.
	var starts, widths []int
	for rest, pos := s, 0; rest != ""; {
		cluster, w, r := NextCluster(rest)
		starts = append(starts, pos)
		widths = append(widths, w)
		pos += len(cluster)
		rest = r
	}
	cut := len(s)
	for i := len(starts) - 1; i >= 0 && used+widths[i] <= width; i-- {
		used += widths[i]
		cut = starts[i]
	}
	return s[cut:], used
}

// Truncate returns s cut to at most width columns. Text that is cut ends in
// an ellipsis. The text is made safe to draw first (see Clean).
func Truncate(s string, width int) string {
	s = Clean(s)
	if width <= 0 {
		return ""
	}
	if Width(s) <= width {
		return s
	}
	dots, w := mark(width)
	head, _ := take(s, width-w)
	return head + dots
}

// TruncateMiddle returns s cut to at most width columns by removing text from
// its middle, so that both the start and the end stay readable. A short file
// extension is kept whole: "verylongname.txt" becomes "veryl….txt". The text
// is made safe to draw first (see Clean).
func TruncateMiddle(s string, width int) string {
	s = Clean(s)
	if width <= 0 {
		return ""
	}
	if Width(s) <= width {
		return s
	}
	dots, w := mark(width)
	room := width - w // what is left beside the ellipsis

	var tail string
	var tailWidth int
	if dot := strings.LastIndexByte(s, '.'); dot > 0 {
		if w := Width(s[dot:]); w >= 2 && w <= room/2 {
			tail, tailWidth = s[dot:], w
		}
	}
	if tail == "" {
		tail, tailWidth = takeEnd(s, room/2)
	}
	head, _ := take(s, room-tailWidth)
	return head + dots + tail
}

// TruncateLeft returns s cut to at most width columns by removing text from
// its start, which keeps the end of a path readable: "/usr/local/share"
// becomes "…/share". The text is made safe to draw first (see Clean).
func TruncateLeft(s string, width int) string {
	s = Clean(s)
	if width <= 0 {
		return ""
	}
	if Width(s) <= width {
		return s
	}
	dots, w := mark(width)
	tail, _ := takeEnd(s, width-w)
	return dots + tail
}

// PadRight returns s as exactly width columns: cut if it is too long (see
// Truncate), followed by blanks if it is too short.
func PadRight(s string, width int) string {
	s = Truncate(s, width)
	return exact("", s, blanks(width-Width(s)), width)
}

// PadLeft returns s as exactly width columns: cut if it is too long (see
// Truncate), preceded by blanks if it is too short.
func PadLeft(s string, width int) string {
	s = Truncate(s, width)
	return exact(blanks(width-Width(s)), s, "", width)
}

// Center returns s as exactly width columns, cut if it is too long (see
// Truncate) and otherwise with blanks on both sides. An odd blank goes to the
// right.
func Center(s string, width int) string {
	s = Truncate(s, width)
	free := width - Width(s)
	return exact(blanks(free/2), s, blanks(free-free/2), width)
}

// exact joins left, s and right and makes the result exactly width columns
// wide. Widths do not simply add up: a character that attaches to its
// neighbour (a combining mark at the start of s, say) merges with the blank
// next to it, and the pair takes the room of one. The joined text is therefore
// measured, and blanks are added until it is wide enough.
func exact(left, s, right string, width int) string {
	if width <= 0 {
		return ""
	}
	out := left + s + right
	for missing := width - Width(out); missing > 0; missing = width - Width(out) {
		if right == "" && left != "" {
			left += blanks(missing)
		} else {
			right += blanks(missing)
		}
		out = left + s + right
	}
	return out
}

func blanks(n int) string {
	if n <= 0 {
		return ""
	}
	return strings.Repeat(" ", n)
}
