// Part of go-commander.
// SPDX-License-Identifier: GPL-3.0-or-later

// Package panel is one of the two file lists of the file manager: the
// directory it shows, the cursor, the marks, and how it is drawn.
package panel

import (
	"cmp"
	"errors"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"time"

	"github.com/disfinder/go-commander/internal/theme"
)

// Entry is one row of a panel: a file, a directory, or the way up.
type Entry struct {
	Name    string
	Mode    fs.FileMode // of the entry itself: a link is not followed
	Size    int64
	ModTime time.Time
	Target  string // where a symbolic link points; "" if this is not a link
	Dir     bool   // a directory or a link to one: it can be entered
	Broken  bool   // a link that leads nowhere
	Parent  bool   // the ".." row, the way up
	Marked  bool
}

// Kind returns what the entry is as far as its colour goes.
func (e Entry) Kind() theme.Kind {
	switch {
	case e.Mode&fs.ModeSymlink != 0:
		if e.Broken {
			return theme.BrokenLink
		}
		return theme.Link
	case e.Dir:
		return theme.Dir
	case !e.Mode.IsRegular():
		return theme.Special
	case isProgram(e.Name, e.Mode, runtime.GOOS):
		return theme.Exec
	}
	return theme.File
}

// isProgram reports whether a regular file can be run. Windows has no execute
// permission; there the name says it.
func isProgram(name string, mode fs.FileMode, goos string) bool {
	if goos == "windows" {
		switch strings.ToLower(filepath.Ext(name)) {
		case ".exe", ".com", ".bat", ".cmd":
			return true
		}
		return false
	}
	return mode&0o111 != 0
}

// Panel is a file list: a directory, its entries, a cursor and marks.
type Panel struct {
	Dir        string // the directory shown, as an absolute path
	Home       string // the user's home directory, written "~" in the title
	Entries    []Entry
	Cursor     int // the index of the row under the cursor
	ShowHidden bool

	top  int // the index of the first row on the screen
	page int // the number of rows on the screen, as of the last Draw
}

// New returns a panel that shows dir.
func New(dir string) (*Panel, error) {
	abs, err := filepath.Abs(dir)
	if err != nil {
		return nil, err
	}
	p := &Panel{}
	p.Home, _ = os.UserHomeDir()
	if err := p.load(abs); err != nil {
		return nil, err
	}
	return p, nil
}

// read lists a directory: the way up first (unless dir is a root), then the
// directories, then everything else, each group by name. Capital and small
// letters sort together.
func read(dir string, showHidden bool) ([]Entry, error) {
	list, err := os.ReadDir(dir)
	if err != nil {
		return nil, err
	}
	entries := make([]Entry, 0, len(list)+1)
	if filepath.Dir(dir) != dir {
		entries = append(entries, Entry{Name: "..", Mode: fs.ModeDir, Dir: true, Parent: true})
	}
	for _, de := range list {
		// What the directory itself says is kept if the file cannot be
		// examined, so that it is listed all the same.
		e := Entry{Name: de.Name(), Mode: de.Type(), Dir: de.IsDir()}
		info, err := de.Info()
		if errors.Is(err, fs.ErrNotExist) {
			continue // removed while we were reading
		}
		if err == nil {
			e.Mode, e.Size, e.ModTime, e.Dir = info.Mode(), info.Size(), info.ModTime(), info.IsDir()
		}
		if !showHidden && hidden(e.Name, info) {
			continue
		}
		if e.Mode&fs.ModeSymlink != 0 {
			full := filepath.Join(dir, e.Name)
			e.Target, _ = os.Readlink(full)
			if target, err := os.Stat(full); err != nil {
				e.Broken = true
			} else {
				e.Dir = target.IsDir()
			}
		}
		entries = append(entries, e)
	}

	slices.SortStableFunc(entries, func(a, b Entry) int {
		switch {
		case a.Parent != b.Parent:
			return cmp.Compare(btoi(b.Parent), btoi(a.Parent))
		case a.Dir != b.Dir:
			return cmp.Compare(btoi(b.Dir), btoi(a.Dir))
		}
		if c := cmp.Compare(strings.ToLower(a.Name), strings.ToLower(b.Name)); c != 0 {
			return c
		}
		return cmp.Compare(a.Name, b.Name)
	})
	return entries, nil
}

func btoi(b bool) int {
	if b {
		return 1
	}
	return 0
}

// hidden reports whether a file is one that is normally not listed. info may
// be nil.
func hidden(name string, info fs.FileInfo) bool {
	return strings.HasPrefix(name, ".") || hiddenAttribute(info)
}

// load shows another directory. If it cannot be read the panel stays as it is.
func (p *Panel) load(dir string) error {
	entries, err := read(dir, p.ShowHidden)
	if err != nil {
		return err
	}
	p.Dir, p.Entries, p.Cursor, p.top = dir, entries, 0, 0
	return nil
}

// Reload reads the directory again. The cursor stays on the file it was on,
// and marked files stay marked. If the directory has gone, the panel moves up
// to the nearest directory that can still be read.
func (p *Panel) Reload() error {
	dir := p.Dir
	entries, err := read(dir, p.ShowHidden)
	for err != nil && filepath.Dir(dir) != dir {
		dir = filepath.Dir(dir)
		entries, err = read(dir, p.ShowHidden)
	}
	if err != nil {
		return err
	}
	if dir != p.Dir {
		p.Dir, p.Entries, p.Cursor, p.top = dir, entries, 0, 0
		return nil
	}

	name := ""
	if e := p.Current(); e != nil {
		name = e.Name
	}
	marked := make(map[string]bool)
	for _, e := range p.Entries {
		if e.Marked {
			marked[e.Name] = true
		}
	}
	for i := range entries {
		entries[i].Marked = marked[entries[i].Name] && !entries[i].Parent
	}
	p.Entries = entries
	if !p.Select(name) {
		p.Move(0) // the same row, or the last one if the list got shorter
	}
	return nil
}

// Current returns the entry under the cursor, or nil if the panel is empty.
func (p *Panel) Current() *Entry {
	if p.Cursor < 0 || p.Cursor >= len(p.Entries) {
		return nil
	}
	return &p.Entries[p.Cursor]
}

// Path returns the full path of an entry of this panel.
func (p *Panel) Path(e Entry) string { return filepath.Join(p.Dir, e.Name) }

// Move moves the cursor by delta rows; it stops at the first and last row.
func (p *Panel) Move(delta int) {
	p.Cursor = max(min(p.Cursor+delta, len(p.Entries)-1), 0)
}

// First moves the cursor to the first row.
func (p *Panel) First() { p.Cursor = 0 }

// Last moves the cursor to the last row.
func (p *Panel) Last() { p.Cursor = max(len(p.Entries)-1, 0) }

// PageUp moves the cursor up by what fits on the screen, less one row, so
// that one row of the old page stays in view.
func (p *Panel) PageUp() { p.Move(-max(p.page-1, 1)) }

// PageDown moves the cursor down in the same way.
func (p *Panel) PageDown() { p.Move(max(p.page-1, 1)) }

// Select puts the cursor on the entry with the given name. It reports
// whether there is one.
func (p *Panel) Select(name string) bool {
	for i, e := range p.Entries {
		if e.Name == name {
			p.Cursor = i
			return true
		}
	}
	return false
}

// Open enters the directory under the cursor. changed is false if the cursor
// is not on a directory, or if the directory could not be read.
func (p *Panel) Open() (changed bool, err error) {
	e := p.Current()
	switch {
	case e == nil || !e.Dir:
		return false, nil
	case e.Parent:
		before := p.Dir
		err := p.Up()
		return p.Dir != before, err
	}
	if err := p.load(filepath.Join(p.Dir, e.Name)); err != nil {
		return false, err
	}
	return true, nil
}

// Up goes to the parent directory and puts the cursor on the directory that
// was left. In a root directory it does nothing.
func (p *Panel) Up() error {
	parent := filepath.Dir(p.Dir)
	if parent == p.Dir {
		return nil
	}
	from := filepath.Base(p.Dir)
	if err := p.load(parent); err != nil {
		return err
	}
	p.Select(from)
	return nil
}

// ToggleMark marks the entry under the cursor, or takes its mark off, and
// moves the cursor down. The way up cannot be marked.
func (p *Panel) ToggleMark() {
	if e := p.Current(); e != nil && !e.Parent {
		e.Marked = !e.Marked
	}
	p.Move(1)
}

// MarkMatching marks (or, with mark false, unmarks) the entries whose names
// match a shell pattern: "*" stands for any text, "?" for one character,
// "[a-z]" for one character of a set. It returns the number of entries that
// match. A malformed pattern is an error and changes nothing.
func (p *Panel) MarkMatching(pattern string, mark bool) (int, error) {
	if _, err := path.Match(pattern, ""); err != nil {
		return 0, err
	}
	n := 0
	for i := range p.Entries {
		e := &p.Entries[i]
		if e.Parent {
			continue
		}
		if ok, _ := path.Match(pattern, e.Name); ok {
			e.Marked = mark
			n++
		}
	}
	return n, nil
}

// InvertMarks marks what is not marked and unmarks what is.
func (p *Panel) InvertMarks() {
	for i := range p.Entries {
		if e := &p.Entries[i]; !e.Parent {
			e.Marked = !e.Marked
		}
	}
}

// Unmark takes the mark off the entries with the given names.
func (p *Panel) Unmark(names ...string) {
	for i := range p.Entries {
		if slices.Contains(names, p.Entries[i].Name) {
			p.Entries[i].Marked = false
		}
	}
}

// Marked returns how many entries are marked and the total size of the
// marked files.
func (p *Panel) Marked() (count int, size int64) {
	for _, e := range p.Entries {
		if e.Marked {
			count++
			if e.Mode.IsRegular() {
				size += e.Size
			}
		}
	}
	return count, size
}

// Selected returns the entries a command applies to: the marked ones, or, if
// nothing is marked, the one under the cursor. The way up is never selected.
func (p *Panel) Selected() []Entry {
	var out []Entry
	for _, e := range p.Entries {
		if e.Marked {
			out = append(out, e)
		}
	}
	if e := p.Current(); out == nil && e != nil && !e.Parent {
		out = []Entry{*e}
	}
	return out
}
