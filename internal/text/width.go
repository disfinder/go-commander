// Part of go-commander.
// SPDX-License-Identifier: GPL-3.0-or-later

// Package text measures and lays out text for a terminal: how many columns a
// string occupies, and how to cut or pad it to an exact number of columns.
//
// A terminal draws text cluster by cluster, where a cluster is what a reader
// sees as one character (a letter with its accents, an emoji sequence), and a
// cluster is one or two columns wide. Everything here works on clusters.
package text

import (
	"os"
	"strings"
	"unicode/utf8"

	"github.com/clipperhouse/displaywidth"
)

// widthOptions is the single source of truth for display widths. It mirrors the
// options the terminal backend (tcell) uses, so that a string measured here
// occupies exactly that many cells when it is drawn.
var widthOptions = func() displaywidth.Options {
	switch strings.ToLower(os.Getenv("RUNEWIDTH_EASTASIAN")) {
	case "1", "true", "yes":
		return displaywidth.Options{EastAsianWidth: true}
	}
	return displaywidth.Options{}
}()

// NextCluster splits the first display cluster off s. It returns the cluster,
// the number of terminal columns it occupies, and the rest of s.
//
// A cluster is a grapheme cluster; zero-width clusters are joined to the one
// that follows, because a terminal cell cannot hold nothing. The result is
// ("", 0, "") only for an empty string, and the width is 0 only when the whole
// remainder of s is zero-width.
func NextCluster(s string) (cluster string, width int, rest string) {
	if s == "" {
		return "", 0, ""
	}
	// Printable ASCII not followed by a possible combining character.
	if s[0] >= ' ' && s[0] <= '~' && (len(s) == 1 || s[1] < utf8.RuneSelf) {
		return s[:1], 1, s[1:]
	}
	n := 0
	g := widthOptions.StringGraphemes(s)
	for width == 0 && g.Next() {
		n += len(g.Value())
		width = g.Width()
	}
	return s[:n], width, s[n:]
}

// Width returns the number of terminal columns s occupies when drawn as
// it is. Text that may hold unprintable characters should go through Clean
// first.
func Width(s string) int {
	return widthOptions.String(s)
}

// EastAsianWidth reports whether widths are measured the way terminals set
// up for Chinese, Japanese or Korean do: with the characters of "ambiguous"
// width two columns wide. Those include the ellipsis and the characters that
// frames are drawn with.
func EastAsianWidth() bool { return widthOptions.EastAsianWidth }

// UseEastAsianWidth switches that way of measuring on or off. The program
// follows the environment (see widthOptions) and has no need to call this;
// it is here so that tests can try both ways.
func UseEastAsianWidth(on bool) { widthOptions = displaywidth.Options{EastAsianWidth: on} }
