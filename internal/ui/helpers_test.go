// Part of go-commander.
// SPDX-License-Identifier: GPL-3.0-or-later

package ui

import (
	"strings"
	"testing"

	"github.com/disfinder/go-commander/internal/theme"
	"github.com/disfinder/go-commander/internal/tty"
)

// newDisplay returns a display on an in-memory screen with the default theme.
func newDisplay(cols, lines int) (*Display, *tty.MemScreen) {
	scr := tty.NewMemScreen(cols, lines)
	return NewDisplay(scr, theme.Default()), scr
}

// block returns the lines of a screen text that are not empty, without the
// indentation they have in common: the drawn thing, wherever it stands.
func block(screen string) []string {
	var lines []string
	indent := -1
	for _, line := range strings.Split(screen, "\n") {
		if strings.TrimSpace(line) == "" {
			continue
		}
		lead := len(line) - len(strings.TrimLeft(line, " "))
		if indent < 0 || lead < indent {
			indent = lead
		}
		lines = append(lines, line)
	}
	for i := range lines {
		lines[i] = lines[i][indent:]
	}
	return lines
}

// wantBlock compares the non-empty part of a screen text with the lines of a
// picture. The picture starts with a newline that is not part of it.
func wantBlock(t *testing.T, screen, picture string) {
	t.Helper()
	got := strings.Join(block(screen), "\n")
	want := strings.Trim(picture, "\n")
	if got != want {
		t.Errorf("the screen shows\n%s\nwant\n%s", got, want)
	}
}

// find returns the position of the first occurrence of s on the screen.
func find(t *testing.T, scr *tty.MemScreen, s string) (x, y int) {
	t.Helper()
	_, lines := scr.Size()
	for y := 0; y < lines; y++ {
		line := scr.Line(y)
		if i := strings.Index(line, s); i >= 0 {
			return len([]rune(line[:i])), y
		}
	}
	t.Fatalf("%q is not on the screen:\n%s", s, scr.Text())
	return 0, 0
}

// gone is a screen whose terminal has gone away: waiting for input ends at once.
type gone struct{ *tty.MemScreen }

func (gone) PollEvent(block bool) tty.Event { return nil }

// dots is a layer that fills the screen with dots.
type dots struct{}

func (dots) Draw(c tty.Canvas, th *theme.Theme) {
	w, h := c.Size()
	c.Fill(tty.Rect{W: w, H: h}, '.', th.Text)
}

// label is a layer that writes a text at the top left.
type label string

func (l label) Draw(c tty.Canvas, th *theme.Theme) { c.Text(0, 0, string(l), th.Text) }
