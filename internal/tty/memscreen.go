// Part of go-commander.
// SPDX-License-Identifier: GPL-3.0-or-later

package tty

import (
	"fmt"
	"strings"
)

// MemScreen is a Screen that lives in memory. Tests use it in place of a
// terminal: input comes from a script, and what was drawn can be read back as
// text.
//
// Dialogs run their own event loops, so a test cannot interleave "press a
// key" with "look at the screen": the call that runs the dialog does not return
// in between. A script therefore mixes keys with snapshot markers. A snapshot
// is taken when a blocking poll reaches its marker, which is the moment the
// program has drawn everything and waits for the user. A blocking poll on an
// exhausted script panics, so a wrong script fails the test instead of hanging.
type MemScreen struct {
	back  cellGrid // what has been drawn
	front cellGrid // what the terminal shows (back as of the last Show)

	cursorX, cursorY int
	cursorOn         bool

	script    []scriptItem
	snapshots map[string]string
	suspended bool

	// Call counters, for tests that check terminal handling.
	Shows, Syncs, Suspends, Resumes, Finis int
}

// NewMemScreen returns a blank in-memory screen of the given size.
func NewMemScreen(cols, lines int) *MemScreen {
	return &MemScreen{
		back:      newCellGrid(cols, lines),
		front:     newCellGrid(cols, lines),
		snapshots: map[string]string{},
	}
}

func (m *MemScreen) resize(cols, lines int) {
	m.back.resize(cols, lines)
	m.front.resize(cols, lines)
}

// Size implements Screen.
func (m *MemScreen) Size() (cols, lines int) { return m.back.cols, m.back.lines }

// SetCell implements Screen.
func (m *MemScreen) SetCell(x, y int, cluster string, style Style) {
	m.back.set(x, y, cluster, style)
}

// GetCell implements Screen. It reads what was last drawn, shown or not.
func (m *MemScreen) GetCell(x, y int) (string, Style) {
	c := m.back.get(x, y)
	return c.s, c.style
}

// ShowCursor implements Screen.
func (m *MemScreen) ShowCursor(x, y int) { m.cursorX, m.cursorY, m.cursorOn = x, y, true }

// HideCursor implements Screen.
func (m *MemScreen) HideCursor() { m.cursorOn = false }

// Cursor returns the cursor position and whether it is visible.
func (m *MemScreen) Cursor() (x, y int, visible bool) { return m.cursorX, m.cursorY, m.cursorOn }

// Show implements Screen.
func (m *MemScreen) Show() {
	m.Shows++
	copy(m.front.cells, m.back.cells)
}

// Sync implements Screen.
func (m *MemScreen) Sync() {
	m.Syncs++
	copy(m.front.cells, m.back.cells)
}

// Suspend implements Screen.
func (m *MemScreen) Suspend() error {
	m.Suspends++
	m.suspended = true
	return nil
}

// Resume implements Screen.
func (m *MemScreen) Resume() error {
	m.Resumes++
	m.suspended = false
	return nil
}

// Suspended reports whether the screen is between Suspend and Resume.
func (m *MemScreen) Suspended() bool { return m.suspended }

// Fini implements Screen.
func (m *MemScreen) Fini() { m.Finis++ }

// Line returns line y as the terminal shows it, without trailing spaces.
func (m *MemScreen) Line(y int) string {
	if y < 0 || y >= m.front.lines {
		return ""
	}
	var b strings.Builder
	for _, c := range m.front.cells[y*m.front.cols : (y+1)*m.front.cols] {
		b.WriteString(c.s)
	}
	return strings.TrimRight(b.String(), " ")
}

// Text returns what the terminal shows: all lines without trailing spaces,
// joined by newlines.
func (m *MemScreen) Text() string {
	lines := make([]string, m.front.lines)
	for y := range lines {
		lines[y] = m.Line(y)
	}
	return strings.Join(lines, "\n")
}

// StyleAt returns the style of the cell the terminal shows at column x, line y.
func (m *MemScreen) StyleAt(x, y int) Style {
	return m.front.get(x, y).style
}

// Snapshot returns the text captured at the script marker with the given name,
// or "" if that marker was not reached.
func (m *MemScreen) Snapshot(name string) string { return m.snapshots[name] }

// ScriptDone reports whether every script item has been consumed.
func (m *MemScreen) ScriptDone() bool { return len(m.script) == 0 }

type scriptKind int

const (
	scriptKey scriptKind = iota
	scriptSnap
	scriptResize
	scriptDo
)

type scriptItem struct {
	kind        scriptKind
	key         Key
	name        string
	cols, lines int
	do          func()
	// polls > 0 marks an item for a work loop: it is served by the polls-th
	// non-blocking poll after it reaches the head of the script.
	polls int
}

// Script appends items to the input script of a MemScreen.
type Script struct {
	m *MemScreen
}

// Script returns a builder that appends to the screen's input script.
func (m *MemScreen) Script() *Script { return &Script{m} }

// Key appends key presses.
func (s *Script) Key(keys ...Key) *Script {
	for _, k := range keys {
		s.m.script = append(s.m.script, scriptItem{kind: scriptKey, key: k})
	}
	return s
}

// Text appends one key press per character of text.
func (s *Script) Text(text string) *Script {
	for _, r := range text {
		s.Key(Char(r))
	}
	return s
}

// Snap appends a marker: when a blocking poll reaches it, the text on the
// terminal is stored under name.
func (s *Script) Snap(name string) *Script {
	s.m.script = append(s.m.script, scriptItem{kind: scriptSnap, name: name})
	return s
}

// Resize appends a change of the terminal size.
func (s *Script) Resize(cols, lines int) *Script {
	s.m.script = append(s.m.script, scriptItem{kind: scriptResize, cols: cols, lines: lines})
	return s
}

// Do appends a callback: when a blocking poll reaches it, it is run. A test
// uses it to change the world behind the program's back at a known moment,
// for example to create a file between two key presses.
func (s *Script) Do(f func()) *Script {
	s.m.script = append(s.m.script, scriptItem{kind: scriptDo, do: f})
	return s
}

// AfterPolls appends a key press that is delivered to the n-th non-blocking
// poll, that is, while the program is busy (copying files, say) and only
// checks for input in passing.
func (s *Script) AfterPolls(n int, key Key) *Script {
	s.m.script = append(s.m.script, scriptItem{kind: scriptKey, key: key, polls: max(n, 1)})
	return s
}

// SnapAfterPolls appends a snapshot marker that is taken at the n-th
// non-blocking poll.
func (s *Script) SnapAfterPolls(n int, name string) *Script {
	s.m.script = append(s.m.script, scriptItem{kind: scriptSnap, name: name, polls: max(n, 1)})
	return s
}

// PollEvent implements Screen by replaying the script.
func (m *MemScreen) PollEvent(block bool) Event {
	for {
		if len(m.script) == 0 {
			if block {
				panic("tty.MemScreen: the program waits for input but the script is exhausted")
			}
			return nil
		}

		it := &m.script[0]
		if it.polls > 0 {
			if block {
				panic(fmt.Sprintf("tty.MemScreen: script item %+v is meant for a work loop, "+
					"but the program waits for input", *it))
			}
			it.polls--
			if it.polls > 0 {
				return nil
			}
			item := *it
			m.script = m.script[1:]
			if item.kind == scriptSnap {
				m.snapshots[item.name] = m.Text()
				return nil
			}
			return EventKey{Key: item.key}
		}

		if !block {
			return nil
		}

		item := *it
		m.script = m.script[1:]
		switch item.kind {
		case scriptKey:
			return EventKey{Key: item.key}
		case scriptSnap:
			m.snapshots[item.name] = m.Text()
		case scriptDo:
			item.do()
		case scriptResize:
			m.resize(item.cols, item.lines)
			return EventResize{Cols: item.cols, Lines: item.lines}
		}
	}
}
