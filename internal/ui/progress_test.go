// Part of go-commander.
// SPDX-License-Identifier: GPL-3.0-or-later

package ui

import (
	"math"
	"strings"
	"testing"

	"github.com/disfinder/go-commander/internal/tty"
)

func TestProgressPicture(t *testing.T) {
	d, scr := newDisplay(70, 10)
	p := &Progress{
		Title: "Copying",
		Lines: []string{"/home/user/file.iso", "to /mnt/backup/file.iso"},
		Done:  30, Total: 100,
		Note: "12 files, 34M",
		Hint: "Esc stops",
	}
	d.Push(p)
	d.Draw()

	wantBlock(t, scr.Text(), `
╭ Copying ─────────────────────────────────────────────────╮
│ /home/user/file.iso                                      │
│ to /mnt/backup/file.iso                                  │
│ ███████████████░░░░░░░░░░░░░░░░░░░░░░░░░░░░░░░░░░░░  30% │
│ 12 files, 34M                                  Esc stops │
╰──────────────────────────────────────────────────────────╯`)

	x, y := find(t, scr, "█")
	if got := scr.StyleAt(x, y); got != d.Theme.Dialog.Gauge {
		t.Errorf("gauge style = %+v", got)
	}
}

func gaugeLine(t *testing.T, scr *tty.MemScreen) string {
	t.Helper()
	for _, line := range block(scr.Text()) {
		if strings.ContainsAny(line, "█░") {
			return line
		}
	}
	return ""
}

func TestProgressGauge(t *testing.T) {
	tests := []struct {
		done, total int64
		filled      int // of 51 cells
		percent     string
	}{
		{0, 100, 0, "  0%"},
		{1, 100, 0, "  1%"},
		{50, 100, 25, " 50%"},
		{99, 100, 50, " 99%"},
		{100, 100, 51, "100%"},
		{150, 100, 51, "100%"}, // more than expected: the file grew while it was copied
		{-5, 100, 0, "  0%"},
		{math.MaxInt64, math.MaxInt64, 51, "100%"},
		{math.MaxInt64 / 2, math.MaxInt64, 25, " 50%"},
		{999, 1000, 50, " 99%"}, // never "100%" before the end
	}
	for _, tt := range tests {
		d, scr := newDisplay(70, 10)
		d.Push(&Progress{Title: "Copying", Lines: []string{"a"}, Done: tt.done, Total: tt.total})
		d.Draw()
		line := gaugeLine(t, scr)
		if got := strings.Count(line, "█"); got != tt.filled {
			t.Errorf("%d of %d: %d cells filled, want %d", tt.done, tt.total, got, tt.filled)
		}
		if got := strings.Count(line, "█") + strings.Count(line, "░"); got != 51 {
			t.Errorf("%d of %d: the gauge is %d cells long, want 51", tt.done, tt.total, got)
		}
		if !strings.HasSuffix(line, tt.percent+" │") {
			t.Errorf("%d of %d: line %q, want it to end in %q", tt.done, tt.total, line, tt.percent)
		}
	}
}

func TestProgressWithoutTotalHasNoGauge(t *testing.T) {
	d, scr := newDisplay(70, 10)
	d.Push(&Progress{Title: "Deleting", Lines: []string{"/tmp/old/file"}, Note: "3 items", Hint: "Esc stops"})
	d.Draw()
	wantBlock(t, scr.Text(), `
╭ Deleting ────────────────────────────────────────────────╮
│ /tmp/old/file                                            │
│ 3 items                                        Esc stops │
╰──────────────────────────────────────────────────────────╯`)
}

func TestProgressCutsLongPathsInTheMiddle(t *testing.T) {
	d, scr := newDisplay(40, 10)
	d.Push(&Progress{
		Title: "Copying",
		Lines: []string{"/home/user/projects/go-commander/internal/README.md"},
	})
	d.Draw()
	wantBlock(t, scr.Text(), `
╭ Copying ─────────────────────────────╮
│ /home/user/projects/go-commander….md │
╰──────────────────────────────────────╯`)
}

func TestProgressOnATinyScreenDoesNotPanic(t *testing.T) {
	for _, size := range [][2]int{{0, 0}, {1, 1}, {4, 2}, {7, 3}, {12, 5}} {
		d, _ := newDisplay(size[0], size[1])
		d.Push(&Progress{Title: "Copying", Lines: []string{"a", "b"}, Done: 1, Total: 2, Note: "n", Hint: "h"})
		d.Draw()
	}
}
