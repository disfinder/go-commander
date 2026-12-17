// Part of go-commander.
// SPDX-License-Identifier: GPL-3.0-or-later

package panel

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/disfinder/go-commander/internal/text"
	"github.com/disfinder/go-commander/internal/theme"
	"github.com/disfinder/go-commander/internal/tty"
)

// openTree returns a panel on a test tree whose title reads "~/root".
func openTree(t *testing.T) *Panel {
	t.Helper()
	root := tree(t)
	p := open(t, root)
	p.Home = filepath.Dir(root)
	return p
}

func draw(p *Panel, cols, lines int, active bool) *tty.MemScreen {
	scr := tty.NewMemScreen(cols, lines)
	p.Draw(tty.NewCanvas(scr), theme.Default(), active)
	scr.Show()
	return scr
}

// wantScreen compares the screen with a picture. The pictures are drawn with
// the path separator of Unix; the title of the panel has the one of the
// system the test runs on.
func wantScreen(t *testing.T, scr *tty.MemScreen, picture string) {
	t.Helper()
	picture = strings.ReplaceAll(picture, "~/root", "~"+string(filepath.Separator)+"root")
	if got, want := scr.Text(), strings.Trim(picture, "\n"); got != want {
		t.Errorf("the screen shows\n%s\nwant\n%s", got, want)
	}
}

func TestDrawPicture(t *testing.T) {
	wantScreen(t, draw(openTree(t), 40, 11, true), `
╭ ~/root ──────────────────────────────╮
│ Name                Size  Modified   │
│ ../                                  │
│ docs/                     2026-03-07 │
│ src/                      2026-03-07 │
│ apple.txt           1.5K  2026-03-07 │
│ README.md           2.1K  2026-03-07 │
│ run.sh               120  2026-03-07 │
│ Zebra.txt              5  2026-03-07 │
│                                      │
╰───────────────────────────────── 1/7 ╯`)
}

func TestDrawOnAWidePanelShowsTheTimeOfDay(t *testing.T) {
	wantScreen(t, draw(openTree(t), 60, 6, true), `
╭ ~/root ──────────────────────────────────────────────────╮
│ Name                              Size  Modified         │
│ ../                                                      │
│ docs/                                   2026-03-07 09:05 │
│ src/                                    2026-03-07 09:05 │
╰───────────────────────────────────────────────────── 1/7 ╯`)
}

func TestDrawOnANarrowPanelDropsColumns(t *testing.T) {
	wantScreen(t, draw(openTree(t), 30, 5, true), `
╭ ~/root ────────────────────╮
│ Name                  Size │
│ ../                        │
│ docs/                      │
╰─────────────────────── 1/7 ╯`)
	wantScreen(t, draw(openTree(t), 20, 5, true), `
╭ ~/root ──────────╮
│ Name             │
│ ../              │
│ docs/            │
╰───────────── 1/7 ╯`)
}

func TestDrawScrollsToKeepTheCursorInView(t *testing.T) {
	p := openTree(t)
	p.Last()
	wantScreen(t, draw(p, 40, 7, true), `
╭ ~/root ──────────────────────────────╮
│ Name                Size  Modified   │
│ apple.txt           1.5K  2026-03-07 │
│ README.md           2.1K  2026-03-07 │
│ run.sh               120  2026-03-07 │
│ Zebra.txt              5  2026-03-07 │
╰───────────────────────────────── 7/7 ╯`)

	// Moving up inside what is shown does not scroll; moving above it does,
	// by as little as it takes.
	p.Move(-3)
	if got := draw(p, 40, 7, true).Line(2); !strings.Contains(got, "apple.txt") {
		t.Errorf("moving inside the window scrolled it: first row %q", got)
	}
	p.Move(-1)
	wantScreen(t, draw(p, 40, 7, true), `
╭ ~/root ──────────────────────────────╮
│ Name                Size  Modified   │
│ src/                      2026-03-07 │
│ apple.txt           1.5K  2026-03-07 │
│ README.md           2.1K  2026-03-07 │
│ run.sh               120  2026-03-07 │
╰───────────────────────────────── 3/7 ╯`)

	// A taller panel has room for everything: nothing stays scrolled away.
	p.Last()
	draw(p, 40, 7, true)
	if got := draw(p, 40, 12, true).Line(2); !strings.Contains(got, "../") {
		t.Errorf("room is wasted: the first row shows %q", got)
	}
}

func TestDrawSetsThePageSize(t *testing.T) {
	p := openTree(t)
	p.PageDown()
	if p.Cursor != 1 {
		t.Errorf("before the panel was ever drawn a page is one row; cursor at %d", p.Cursor)
	}
	p.First()

	draw(p, 40, 7, true) // four rows of files
	p.PageDown()
	if p.Cursor != 3 {
		t.Errorf("a page down on four rows put the cursor at %d, want 3", p.Cursor)
	}
	p.PageDown()
	p.PageUp()
	if p.Cursor != 3 {
		t.Errorf("a page down to the end and a page up put the cursor at %d, want 3", p.Cursor)
	}
}

func TestDrawMarks(t *testing.T) {
	p := openTree(t)
	p.Move(1)
	p.ToggleMark() // docs
	p.Select("apple.txt")
	p.ToggleMark()
	p.Select("src")
	scr := draw(p, 40, 11, true)
	wantScreen(t, scr, `
╭ ~/root ──────────────────────────────╮
│ Name                Size  Modified   │
│ ../                                  │
│*docs/                     2026-03-07 │
│ src/                      2026-03-07 │
│*apple.txt           1.5K  2026-03-07 │
│ README.md           2.1K  2026-03-07 │
│ run.sh               120  2026-03-07 │
│ Zebra.txt              5  2026-03-07 │
│                                      │
╰ 2 marked, 1.5K ───────────────── 3/7 ╯`)

	th := theme.Default()
	if got := scr.StyleAt(3, 3); got != th.Marked {
		t.Errorf("a marked row has style %+v", got)
	}
	if got := scr.StyleAt(3, 10); got != th.Marked {
		t.Errorf("the count of marked files has style %+v", got)
	}
}

func TestDrawFooterOnANarrowPanel(t *testing.T) {
	p := openTree(t)
	p.MarkMatching("*", true)

	if got, want := draw(p, 30, 5, true).Line(4), "╰ 6 marked, 3.7K ─────── 1/7 ╯"; got != want {
		t.Errorf("bottom line = %q, want %q", got, want)
	}
	// What is marked matters more than the position: when both do not fit,
	// the position goes, and then the count is cut.
	if got, want := draw(p, 20, 5, true).Line(4), "╰ 6 marked, 3.7K ──╯"; got != want {
		t.Errorf("bottom line = %q, want %q", got, want)
	}
	if got, want := draw(p, 16, 5, true).Line(4), "╰ 6 marked, 3… ╯"; got != want {
		t.Errorf("bottom line = %q, want %q", got, want)
	}
}

func TestDrawStyles(t *testing.T) {
	th := theme.Default()
	for _, active := range []bool{true, false} {
		p := openTree(t)
		scr := draw(p, 40, 11, active)

		frame, title := th.Frame, th.Title
		if active {
			frame, title = th.FrameActive, th.TitleActive
		}
		for _, at := range [][2]int{{0, 0}, {39, 0}, {0, 5}, {39, 5}, {0, 10}, {39, 10}, {20, 0}, {20, 10}, {35, 10}} {
			if got := scr.StyleAt(at[0], at[1]); got != frame {
				t.Errorf("active=%v: the frame at %v has style %+v, want %+v", active, at, got, frame)
			}
		}
		if got := scr.StyleAt(2, 0); got != title {
			t.Errorf("active=%v: the title has style %+v, want %+v", active, got, title)
		}
		if got := scr.StyleAt(2, 1); got != th.Header {
			t.Errorf("active=%v: the header has style %+v", active, got)
		}

		// The cursor bar covers the whole row, not just the name.
		bar := th.RowStyle(theme.Dir, false, true, active)
		for x := 1; x <= 38; x++ {
			if got := scr.StyleAt(x, 2); got != bar {
				t.Fatalf("active=%v: the cursor row at column %d has style %+v, want %+v", active, x, got, bar)
			}
		}
		if got := scr.StyleAt(2, 3); got != th.Kinds[theme.Dir] {
			t.Errorf("active=%v: a directory has style %+v", active, got)
		}
		if got := scr.StyleAt(2, 5); got != th.Kinds[theme.File] {
			t.Errorf("active=%v: a file has style %+v", active, got)
		}
		if got := scr.StyleAt(2, 9); got != th.Text {
			t.Errorf("active=%v: an empty row has style %+v", active, got)
		}
	}
}

func TestDrawLongAndWideNames(t *testing.T) {
	root := tree(t)
	wide := string(rune(0x4e16)) + string(rune(0x754c)) + ".txt"
	writeFile(t, filepath.Join(root, "a-very-long-file-name-that-does-not-fit.tar.gz"), 1, 0o644)
	writeFile(t, filepath.Join(root, wide), 1, 0o644)
	if err := os.Mkdir(filepath.Join(root, "a-directory-with-a-long-name"), 0o755); err != nil {
		t.Fatal(err)
	}
	p := open(t, root)
	scr := draw(p, 40, 14, true)

	// A name that does not fit loses its middle and keeps its ending; a
	// directory keeps its slash.
	for _, want := range []string{" a-very-long-fi….gz  ", " a-directo…ng-name/  ", " " + wide + "            "} {
		if !strings.Contains(scr.Text(), want) {
			t.Errorf("the screen lacks %q:\n%s", want, scr.Text())
		}
	}
	// Whatever the names are, every row is exactly as wide as the panel.
	for y := 0; y < 14; y++ {
		if w := text.Width(scr.Line(y)); w != 40 {
			t.Errorf("line %d is %d columns wide: %q", y, w, scr.Line(y))
		}
		if cluster, _ := scr.GetCell(39, y); !strings.ContainsAny(cluster, "│╮╯") {
			t.Errorf("line %d does not end in the frame: %q", y, scr.Line(y))
		}
	}
}

func TestTitle(t *testing.T) {
	sep := string(filepath.Separator)
	root := tree(t)
	parent := filepath.Dir(root)
	tests := []struct {
		name, home, dir, want string
	}{
		{"below the home directory", parent, root, "~" + sep + "root"},
		{"deeper", parent, filepath.Join(root, "docs"), "~" + sep + "root" + sep + "docs"},
		{"the home directory itself", root, root, "~"},
		{"a neighbour whose name starts like the home directory", filepath.Join(parent, "ro"), root, root},
		{"no home directory", "", root, root},
	}
	for _, tt := range tests {
		p := open(t, tt.dir)
		p.Home = tt.home
		if got := p.title(); got != tt.want {
			t.Errorf("%s: title = %q, want %q", tt.name, got, tt.want)
		}
	}

	// A long title loses its start, because the end says where we are.
	p := open(t, filepath.Join(root, "docs"))
	p.Home = ""
	top := draw(p, 30, 5, true).Line(0)
	if !strings.HasPrefix(top, "╭ …") || !strings.Contains(top, "root"+sep+"docs ") || text.Width(top) != 30 {
		t.Errorf("top line = %q", top)
	}
}

func TestDrawAnEmptyPanel(t *testing.T) {
	scr := draw(&Panel{}, 20, 5, true)
	if got := scr.Line(4); got != "╰───────────── 0/0 ╯" {
		t.Errorf("bottom line = %q", got)
	}
}

// Whatever its size, a panel draws inside its canvas and nowhere else.
func TestDrawStaysInsideItsCanvas(t *testing.T) {
	p := openTree(t)
	p.MarkMatching("*", true)
	th := theme.Default()
	const cols, lines, x0, y0 = 60, 20, 3, 2
	for h := 0; h <= 9; h++ {
		for w := 0; w <= 45; w++ {
			scr := tty.NewMemScreen(cols, lines)
			for y := 0; y < lines; y++ {
				for x := 0; x < cols; x++ {
					scr.SetCell(x, y, "#", tty.Style{})
				}
			}
			p.Draw(tty.NewCanvas(scr).Sub(tty.Rect{X: x0, Y: y0, W: w, H: h}), th, true)
			for y := 0; y < lines; y++ {
				for x := 0; x < cols; x++ {
					inside := x >= x0 && x < x0+w && y >= y0 && y < y0+h
					cluster, _ := scr.GetCell(x, y)
					if !inside && cluster != "#" {
						t.Fatalf("a %dx%d panel drew %q outside its canvas at %d,%d", w, h, cluster, x, y)
					}
					if inside && cluster == "#" {
						t.Fatalf("a %dx%d panel left the cell at %d,%d as it found it", w, h, x, y)
					}
				}
			}
		}
	}
}
