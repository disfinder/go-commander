// Part of go-commander.
// SPDX-License-Identifier: GPL-3.0-or-later

package panel

import (
	"io/fs"
	"os"
	"path/filepath"
	"reflect"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/disfinder/go-commander/internal/theme"
)

// stamp is the modification time of everything in a test tree.
var stamp = time.Date(2026, time.March, 7, 9, 5, 0, 0, time.Local)

func writeFile(t *testing.T, path string, size int, mode fs.FileMode) {
	t.Helper()
	if err := os.WriteFile(path, []byte(strings.Repeat("x", size)), mode); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(path, mode); err != nil { // WriteFile is subject to the umask
		t.Fatal(err)
	}
}

func setTime(t *testing.T, paths ...string) {
	t.Helper()
	for _, p := range paths {
		if err := os.Chtimes(p, stamp, stamp); err != nil {
			t.Fatal(err)
		}
	}
}

// tree builds a directory to browse:
//
//	root/
//	  docs/         (empty)
//	  src/          (empty)
//	  .hidden       1 byte
//	  README.md     2100 bytes
//	  Zebra.txt     5 bytes
//	  apple.txt     1536 bytes
//	  run.sh        120 bytes, executable
func tree(t *testing.T) string {
	t.Helper()
	root := filepath.Join(t.TempDir(), "root")
	for _, dir := range []string{root, filepath.Join(root, "docs"), filepath.Join(root, "src")} {
		if err := os.Mkdir(dir, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	writeFile(t, filepath.Join(root, ".hidden"), 1, 0o644)
	writeFile(t, filepath.Join(root, "README.md"), 2100, 0o644)
	writeFile(t, filepath.Join(root, "Zebra.txt"), 5, 0o644)
	writeFile(t, filepath.Join(root, "apple.txt"), 1536, 0o644)
	writeFile(t, filepath.Join(root, "run.sh"), 120, 0o755)
	setTime(t, filepath.Join(root, ".hidden"), filepath.Join(root, "README.md"), filepath.Join(root, "Zebra.txt"),
		filepath.Join(root, "apple.txt"), filepath.Join(root, "run.sh"),
		filepath.Join(root, "docs"), filepath.Join(root, "src"), root)
	return root
}

func open(t *testing.T, dir string) *Panel {
	t.Helper()
	p, err := New(dir)
	if err != nil {
		t.Fatal(err)
	}
	return p
}

func names(p *Panel) []string {
	var out []string
	for _, e := range p.Entries {
		out = append(out, e.Name)
	}
	return out
}

func markedNames(p *Panel) []string {
	var out []string
	for _, e := range p.Entries {
		if e.Marked {
			out = append(out, e.Name)
		}
	}
	return out
}

func entry(t *testing.T, p *Panel, name string) Entry {
	t.Helper()
	for _, e := range p.Entries {
		if e.Name == name {
			return e
		}
	}
	t.Fatalf("no entry %q in %v", name, names(p))
	return Entry{}
}

func current(p *Panel) string {
	if e := p.Current(); e != nil {
		return e.Name
	}
	return ""
}

var listing = []string{"..", "docs", "src", "apple.txt", "README.md", "run.sh", "Zebra.txt"}

func TestLoadListsDirectoriesFirstThenByName(t *testing.T) {
	p := open(t, tree(t))
	// Capitals and small letters sort together, and hidden files are left out.
	if got := names(p); !reflect.DeepEqual(got, listing) {
		t.Errorf("entries = %v\n      want %v", got, listing)
	}
	if p.Cursor != 0 {
		t.Errorf("the cursor starts at row %d, want 0", p.Cursor)
	}
}

func TestShowHidden(t *testing.T) {
	p := open(t, tree(t))
	p.ShowHidden = true
	if err := p.Reload(); err != nil {
		t.Fatal(err)
	}
	want := []string{"..", "docs", "src", ".hidden", "apple.txt", "README.md", "run.sh", "Zebra.txt"}
	if got := names(p); !reflect.DeepEqual(got, want) {
		t.Errorf("entries = %v\n      want %v", got, want)
	}
}

func TestEntryDetails(t *testing.T) {
	p := open(t, tree(t))

	readme := entry(t, p, "README.md")
	if readme.Size != 2100 || !readme.ModTime.Equal(stamp) || !readme.Mode.IsRegular() {
		t.Errorf("README.md = %+v", readme)
	}
	if readme.Dir || readme.Parent || readme.Broken || readme.Marked || readme.Target != "" {
		t.Errorf("README.md has a flag set that it should not have: %+v", readme)
	}
	if readme.Kind() != theme.File {
		t.Errorf("README.md is of kind %d, want a plain file", readme.Kind())
	}

	docs := entry(t, p, "docs")
	if !docs.Dir || docs.Parent || docs.Kind() != theme.Dir || !docs.ModTime.Equal(stamp) {
		t.Errorf("docs = %+v", docs)
	}

	up := entry(t, p, "..")
	if !up.Dir || !up.Parent || up.Kind() != theme.Dir {
		t.Errorf("the way up = %+v", up)
	}

	if runtime.GOOS != "windows" { // which has no execute permission
		if got := entry(t, p, "run.sh").Kind(); got != theme.Exec {
			t.Errorf("run.sh is of kind %d, want an executable", got)
		}
	}
}

func TestKindOfSpecialFilesAndPrograms(t *testing.T) {
	for mode, want := range map[fs.FileMode]theme.Kind{
		0o644:                             theme.File,
		fs.ModeDir | 0o755:                theme.Dir,
		fs.ModeDevice | 0o600:             theme.Special,
		fs.ModeDevice | fs.ModeCharDevice: theme.Special,
		fs.ModeNamedPipe | 0o644:          theme.Special,
		fs.ModeSocket | 0o755:             theme.Special,
		fs.ModeIrregular:                  theme.Special,
		fs.ModeSymlink | 0o777:            theme.Link,
	} {
		e := Entry{Name: "x", Mode: mode, Dir: mode.IsDir()}
		if got := e.Kind(); got != want {
			t.Errorf("mode %v: kind %d, want %d", mode, got, want)
		}
	}
	if got := (Entry{Name: "x", Mode: fs.ModeSymlink, Broken: true}).Kind(); got != theme.BrokenLink {
		t.Errorf("a broken link is of kind %d", got)
	}
	if got := (Entry{Name: "x", Mode: fs.ModeSymlink, Dir: true}).Kind(); got != theme.Link {
		t.Errorf("a link to a directory is of kind %d, want a link", got)
	}
	if !isProgram("setup.EXE", 0o666, "windows") || !isProgram("a.bat", 0o666, "windows") {
		t.Errorf("on Windows the name says what a program is")
	}
	if isProgram("notes.txt", 0o666, "windows") || isProgram("setup.exe", 0o644, "linux") {
		t.Errorf("a file was taken for a program")
	}
	if !isProgram("tool", 0o700, "linux") || !isProgram("tool", 0o601, "linux") || isProgram("tool", 0o644, "linux") {
		t.Errorf("elsewhere the execute permission says what a program is")
	}
}

func TestLinks(t *testing.T) {
	root := tree(t)
	for link, target := range map[string]string{"to-docs": "docs", "to-file": "README.md", "broken": "nowhere"} {
		if err := os.Symlink(target, filepath.Join(root, link)); err != nil {
			t.Skipf("symbolic links are not available: %v", err)
		}
	}
	p := open(t, root)

	// A link to a directory can be entered, so it stands with the directories.
	want := []string{"..", "docs", "src", "to-docs", "apple.txt", "broken", "README.md", "run.sh", "to-file", "Zebra.txt"}
	if got := names(p); !reflect.DeepEqual(got, want) {
		t.Errorf("entries = %v\n      want %v", got, want)
	}

	toDocs := entry(t, p, "to-docs")
	if !toDocs.Dir || toDocs.Broken || toDocs.Target != "docs" || toDocs.Kind() != theme.Link {
		t.Errorf("to-docs = %+v", toDocs)
	}
	toFile := entry(t, p, "to-file")
	if toFile.Dir || toFile.Broken || toFile.Target != "README.md" || toFile.Kind() != theme.Link {
		t.Errorf("to-file = %+v", toFile)
	}
	broken := entry(t, p, "broken")
	if broken.Dir || !broken.Broken || broken.Target != "nowhere" || broken.Kind() != theme.BrokenLink {
		t.Errorf("broken = %+v", broken)
	}

	// Entering a link to a directory keeps the path the user took, so that
	// going up leads back.
	p.Select("to-docs")
	if changed, err := p.Open(); !changed || err != nil {
		t.Fatalf("Open = %v, %v", changed, err)
	}
	if p.Dir != filepath.Join(root, "to-docs") {
		t.Errorf("Dir = %q", p.Dir)
	}
	if err := p.Up(); err != nil || p.Dir != root || current(p) != "to-docs" {
		t.Errorf("after going up: Dir = %q, cursor on %q, err = %v", p.Dir, current(p), err)
	}
}

func fsRoot(t *testing.T) string {
	t.Helper()
	wd, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	return filepath.VolumeName(wd) + string(filepath.Separator)
}

func TestTheRootHasNoWayUp(t *testing.T) {
	p := open(t, fsRoot(t))
	for _, e := range p.Entries {
		if e.Parent || e.Name == ".." {
			t.Errorf("the root directory lists a way up")
		}
	}
	if err := p.Up(); err != nil || p.Dir != fsRoot(t) {
		t.Errorf("going up from the root: Dir = %q, err = %v", p.Dir, err)
	}
}

func TestNewMakesThePathAbsolute(t *testing.T) {
	root := tree(t)
	t.Chdir(root)
	p := open(t, "docs")
	wd, _ := os.Getwd() // the temporary directory may be reached through a link
	if want := filepath.Join(wd, "docs"); p.Dir != want {
		t.Errorf("Dir = %q, want %q", p.Dir, want)
	}
}

func TestNewFailsWhenTheDirectoryCannotBeRead(t *testing.T) {
	root := tree(t)
	if _, err := New(filepath.Join(root, "missing")); err == nil {
		t.Errorf("New on a missing directory must fail")
	}
	if _, err := New(filepath.Join(root, "README.md")); err == nil {
		t.Errorf("New on a file must fail")
	}
}

func TestCursorMovement(t *testing.T) {
	p := open(t, tree(t))
	last := len(listing) - 1
	steps := []struct {
		name string
		do   func()
		want int
	}{
		{"down", func() { p.Move(1) }, 1},
		{"down two", func() { p.Move(2) }, 3},
		{"up", func() { p.Move(-1) }, 2},
		{"up beyond the first row", func() { p.Move(-10) }, 0},
		{"down beyond the last row", func() { p.Move(100) }, last},
		{"first", func() { p.First() }, 0},
		{"last", func() { p.Last() }, last},
		{"a page down from the last row", func() { p.PageDown() }, last},
	}
	for _, s := range steps {
		s.do()
		if p.Cursor != s.want {
			t.Fatalf("%s: cursor at %d, want %d", s.name, p.Cursor, s.want)
		}
	}
}

func TestOpenAndUp(t *testing.T) {
	root := tree(t)
	p := open(t, root)

	p.Select("README.md")
	if changed, err := p.Open(); changed || err != nil {
		t.Errorf("Open on a file = %v, %v; want nothing to happen", changed, err)
	}
	if p.Dir != root || current(p) != "README.md" {
		t.Errorf("Open on a file moved the panel")
	}

	p.Select("docs")
	if changed, err := p.Open(); !changed || err != nil {
		t.Fatalf("Open on a directory = %v, %v", changed, err)
	}
	if p.Dir != filepath.Join(root, "docs") || p.Cursor != 0 || !reflect.DeepEqual(names(p), []string{".."}) {
		t.Errorf("in docs: Dir = %q, cursor %d, entries %v", p.Dir, p.Cursor, names(p))
	}

	// The way up leads back, and the cursor lands on where we came from.
	if changed, err := p.Open(); !changed || err != nil {
		t.Fatalf("Open on the way up = %v, %v", changed, err)
	}
	if p.Dir != root || current(p) != "docs" {
		t.Errorf("back in the root: Dir = %q, cursor on %q", p.Dir, current(p))
	}

	p.Select("src")
	p.Open()
	if err := p.Up(); err != nil || p.Dir != root || current(p) != "src" {
		t.Errorf("Up: Dir = %q, cursor on %q, err = %v", p.Dir, current(p), err)
	}
}

func TestOpenFailureLeavesThePanelAlone(t *testing.T) {
	if runtime.GOOS == "windows" || os.Getuid() == 0 {
		t.Skip("needs a directory that cannot be read")
	}
	root := tree(t)
	locked := filepath.Join(root, "docs")
	if err := os.Chmod(locked, 0); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.Chmod(locked, 0o755) })

	p := open(t, root)
	p.Select("docs")
	changed, err := p.Open()
	if changed || err == nil {
		t.Fatalf("Open on an unreadable directory = %v, %v", changed, err)
	}
	if p.Dir != root || current(p) != "docs" || !reflect.DeepEqual(names(p), listing) {
		t.Errorf("the failed Open changed the panel: Dir = %q, cursor on %q", p.Dir, current(p))
	}
}

func TestReloadKeepsTheCursorAndTheMarks(t *testing.T) {
	root := tree(t)
	p := open(t, root)
	p.MarkMatching("*.txt", true)
	p.Select("README.md")

	writeFile(t, filepath.Join(root, "aaa.txt"), 1, 0o644) // sorts before the cursor
	if err := os.Remove(filepath.Join(root, "Zebra.txt")); err != nil {
		t.Fatal(err)
	}
	if err := p.Reload(); err != nil {
		t.Fatal(err)
	}

	want := []string{"..", "docs", "src", "aaa.txt", "apple.txt", "README.md", "run.sh"}
	if got := names(p); !reflect.DeepEqual(got, want) {
		t.Errorf("entries = %v\n      want %v", got, want)
	}
	if current(p) != "README.md" {
		t.Errorf("the cursor is on %q, want it to stay on README.md", current(p))
	}
	if got := markedNames(p); !reflect.DeepEqual(got, []string{"apple.txt"}) {
		t.Errorf("marked = %v, want the mark on apple.txt to stay and no new ones", got)
	}
}

func TestReloadWhenTheFileUnderTheCursorIsGone(t *testing.T) {
	root := tree(t)
	p := open(t, root)
	p.Select("run.sh")
	os.Remove(filepath.Join(root, "run.sh"))
	if err := p.Reload(); err != nil {
		t.Fatal(err)
	}
	if current(p) != "Zebra.txt" {
		t.Errorf("the cursor is on %q, want the row that moved up into its place", current(p))
	}

	os.Remove(filepath.Join(root, "Zebra.txt"))
	if err := p.Reload(); err != nil {
		t.Fatal(err)
	}
	if current(p) != "README.md" {
		t.Errorf("the cursor is on %q, want the new last row", current(p))
	}
}

func TestReloadClimbsWhenTheDirectoryIsGone(t *testing.T) {
	root := tree(t)
	deep := filepath.Join(root, "docs", "a", "b")
	if err := os.MkdirAll(deep, 0o755); err != nil {
		t.Fatal(err)
	}
	p := open(t, deep)
	if err := os.RemoveAll(filepath.Join(root, "docs")); err != nil {
		t.Fatal(err)
	}
	if err := p.Reload(); err != nil {
		t.Fatalf("Reload = %v, want the panel to move to a directory that still exists", err)
	}
	if p.Dir != root {
		t.Errorf("Dir = %q, want %q", p.Dir, root)
	}
	if p.Cursor < 0 || p.Cursor >= len(p.Entries) {
		t.Errorf("cursor %d is outside the %d entries", p.Cursor, len(p.Entries))
	}
}

func TestToggleMark(t *testing.T) {
	p := open(t, tree(t))

	p.ToggleMark() // on the way up, which cannot be marked
	if len(markedNames(p)) != 0 || p.Cursor != 1 {
		t.Errorf("marking the way up: marked %v, cursor %d", markedNames(p), p.Cursor)
	}
	p.ToggleMark() // docs
	p.ToggleMark() // src
	if got := markedNames(p); !reflect.DeepEqual(got, []string{"docs", "src"}) || p.Cursor != 3 {
		t.Errorf("marked %v, cursor %d", got, p.Cursor)
	}
	p.Move(-1)
	p.ToggleMark() // src again
	if got := markedNames(p); !reflect.DeepEqual(got, []string{"docs"}) {
		t.Errorf("marking twice must take the mark off: %v", got)
	}

	// On the last row the mark is set and the cursor stays.
	p.Last()
	p.ToggleMark()
	if p.Cursor != len(listing)-1 || !entry(t, p, "Zebra.txt").Marked {
		t.Errorf("on the last row: cursor %d, marked %v", p.Cursor, markedNames(p))
	}
}

func TestMarkedTotals(t *testing.T) {
	p := open(t, tree(t))
	if n, size := p.Marked(); n != 0 || size != 0 {
		t.Errorf("nothing marked: %d, %d", n, size)
	}
	p.MarkMatching("*", true)
	n, size := p.Marked()
	if n != 6 {
		t.Errorf("%d marked, want all 6 but the way up", n)
	}
	// Only files have a size worth adding up.
	if want := int64(1536 + 2100 + 120 + 5); size != want {
		t.Errorf("marked size = %d, want %d", size, want)
	}
}

func TestMarkMatching(t *testing.T) {
	p := open(t, tree(t))

	n, err := p.MarkMatching("*.txt", true)
	if n != 2 || err != nil {
		t.Errorf("MarkMatching(*.txt) = %d, %v", n, err)
	}
	if got := markedNames(p); !reflect.DeepEqual(got, []string{"apple.txt", "Zebra.txt"}) {
		t.Errorf("marked = %v", got)
	}

	p.MarkMatching("[r-s]*", true) // adds src and run.sh; small and capital letters differ
	if got := markedNames(p); !reflect.DeepEqual(got, []string{"src", "apple.txt", "run.sh", "Zebra.txt"}) {
		t.Errorf("marked = %v", got)
	}

	n, err = p.MarkMatching("*.txt", false)
	if n != 2 || err != nil {
		t.Errorf("unmarking *.txt = %d, %v", n, err)
	}
	if got := markedNames(p); !reflect.DeepEqual(got, []string{"src", "run.sh"}) {
		t.Errorf("marked = %v", got)
	}

	if n, err := p.MarkMatching("no-such-*", true); n != 0 || err != nil {
		t.Errorf("a pattern that matches nothing = %d, %v", n, err)
	}
	if _, err := p.MarkMatching("[", true); err == nil {
		t.Errorf("a broken pattern must be an error")
	}
	if got := markedNames(p); !reflect.DeepEqual(got, []string{"src", "run.sh"}) {
		t.Errorf("a broken pattern changed the marks: %v", got)
	}

	p.MarkMatching("*", true)
	if entry(t, p, "..").Marked {
		t.Errorf("the way up must never be marked")
	}
}

func TestInvertMarks(t *testing.T) {
	p := open(t, tree(t))
	p.MarkMatching("*.txt", true)
	p.InvertMarks()
	if got := markedNames(p); !reflect.DeepEqual(got, []string{"docs", "src", "README.md", "run.sh"}) {
		t.Errorf("marked = %v", got)
	}
}

func TestUnmark(t *testing.T) {
	p := open(t, tree(t))
	p.MarkMatching("*", true)
	p.Unmark("docs", "run.sh", "no-such-file")
	if got := markedNames(p); !reflect.DeepEqual(got, []string{"src", "apple.txt", "README.md", "Zebra.txt"}) {
		t.Errorf("marked = %v", got)
	}
}

func TestSelected(t *testing.T) {
	root := tree(t)
	p := open(t, root)
	selected := func() []string {
		var out []string
		for _, e := range p.Selected() {
			out = append(out, e.Name)
		}
		return out
	}

	if got := selected(); got != nil {
		t.Errorf("on the way up nothing is selected, got %v", got)
	}
	p.Select("README.md")
	if got := selected(); !reflect.DeepEqual(got, []string{"README.md"}) {
		t.Errorf("without marks the row under the cursor is selected, got %v", got)
	}
	p.MarkMatching("*.txt", true)
	if got := selected(); !reflect.DeepEqual(got, []string{"apple.txt", "Zebra.txt"}) {
		t.Errorf("with marks the marked rows are selected, got %v", got)
	}
	p.First()
	if got := selected(); !reflect.DeepEqual(got, []string{"apple.txt", "Zebra.txt"}) {
		t.Errorf("marks count wherever the cursor is, got %v", got)
	}

	if got, want := p.Path(p.Selected()[0]), filepath.Join(root, "apple.txt"); got != want {
		t.Errorf("Path = %q, want %q", got, want)
	}
}

func TestSelect(t *testing.T) {
	p := open(t, tree(t))
	if !p.Select("run.sh") || current(p) != "run.sh" {
		t.Errorf("Select did not find run.sh")
	}
	if p.Select("no-such-file") || current(p) != "run.sh" {
		t.Errorf("Select of a missing name must leave the cursor alone")
	}
}

func TestEmptyPanel(t *testing.T) {
	p := &Panel{}
	if p.Current() != nil || p.Selected() != nil {
		t.Errorf("an empty panel has no current row")
	}
	// None of these may panic.
	p.Move(1)
	p.First()
	p.Last()
	p.PageUp()
	p.PageDown()
	p.ToggleMark()
	p.InvertMarks()
	p.MarkMatching("*", true)
	p.Select("x")
	if p.Cursor != 0 {
		t.Errorf("cursor = %d", p.Cursor)
	}
}
