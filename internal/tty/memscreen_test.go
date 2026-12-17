// Part of go-commander.
// SPDX-License-Identifier: GPL-3.0-or-later

package tty

import (
	"strings"
	"testing"
)

func TestMemScreenCells(t *testing.T) {
	m := NewMemScreen(10, 3)
	if c, l := m.Size(); c != 10 || l != 3 {
		t.Fatalf("Size() = %d, %d", c, l)
	}

	bold := Style{Fg: Palette(1), Bg: Palette(4), Attrs: AttrBold}
	m.SetCell(2, 1, "x", bold)
	if s, st := m.GetCell(2, 1); s != "x" || st != bold {
		t.Errorf("GetCell = %q %+v", s, st)
	}
	if s, _ := m.GetCell(0, 0); s != " " {
		t.Errorf("an untouched cell must hold a space, got %q", s)
	}

	// Outside the screen: ignored, and reads give nothing.
	m.SetCell(-1, 0, "a", bold)
	m.SetCell(10, 0, "a", bold)
	m.SetCell(0, 3, "a", bold)
	if s, st := m.GetCell(10, 0); s != "" || st != (Style{}) {
		t.Errorf("GetCell outside = %q %+v", s, st)
	}
}

func TestMemScreenTextShowsOnlyFlushedContent(t *testing.T) {
	m := NewMemScreen(6, 2)
	m.SetCell(0, 0, "a", Style{})
	m.SetCell(1, 0, "b", Style{})
	if got := m.Text(); got != "\n" {
		t.Errorf("before Show the terminal is blank, got %q", got)
	}
	m.Show()
	if got := m.Text(); got != "ab\n" {
		t.Errorf("after Show: %q", got)
	}
	if got := m.Line(0); got != "ab" {
		t.Errorf("Line(0) = %q", got)
	}
	if st := m.StyleAt(0, 0); st != (Style{}) {
		t.Errorf("StyleAt = %+v", st)
	}
}

func TestMemScreenWideClusters(t *testing.T) {
	m := NewMemScreen(6, 1)
	m.SetCell(1, 0, "世", Style{})
	m.Show()
	if got := m.Line(0); got != " 世" {
		t.Errorf("wide cluster: %q", got)
	}
	if s, _ := m.GetCell(2, 0); s != "" {
		t.Errorf("the right half of a wide cluster reads as empty, got %q", s)
	}

	// Writing over the right half destroys the wide cluster.
	m.SetCell(2, 0, "x", Style{})
	m.Show()
	if got := m.Line(0); got != "  x" {
		t.Errorf("after overwriting the right half: %q", got)
	}

	// Writing a narrow cluster over the left half frees the right half.
	m.SetCell(3, 0, "界", Style{})
	m.SetCell(3, 0, "y", Style{})
	m.SetCell(5, 0, "|", Style{})
	m.Show()
	if got := m.Line(0); got != "  xy |" {
		t.Errorf("after overwriting the left half: %q", got)
	}

	// A wide cluster does not fit in the last column.
	m2 := NewMemScreen(3, 1)
	m2.SetCell(2, 0, "世", Style{})
	m2.Show()
	if got := m2.Line(0); got != "" {
		t.Errorf("wide cluster in the last column must not be drawn, got %q", got)
	}
}

func TestMemScreenScript(t *testing.T) {
	m := NewMemScreen(8, 2)
	m.Script().Key(Char('a'), F(5)).Snap("one").Text("hi").Resize(4, 1).Key(Named(KeyEnter))

	m.SetCell(0, 0, "Z", Style{})
	m.Show()

	// Plain script items are never handed to a non-blocking poll.
	if ev := m.PollEvent(false); ev != nil {
		t.Fatalf("non-blocking poll got %#v", ev)
	}

	want := []Event{
		EventKey{Char('a')}, EventKey{F(5)},
		EventKey{Char('h')}, EventKey{Char('i')},
		EventResize{4, 1},
		EventKey{Named(KeyEnter)},
	}
	for i, w := range want {
		if got := m.PollEvent(true); got != w {
			t.Fatalf("event %d = %#v, want %#v", i, got, w)
		}
	}
	if c, l := m.Size(); c != 4 || l != 1 {
		t.Errorf("Size after resize = %d, %d", c, l)
	}
	if got := m.Snapshot("one"); got != "Z\n" {
		t.Errorf("snapshot = %q", got)
	}
	if got := m.Snapshot("missing"); got != "" {
		t.Errorf("missing snapshot = %q", got)
	}
	if !m.ScriptDone() {
		t.Errorf("script should be exhausted")
	}
}

func TestMemScreenScriptDuringWork(t *testing.T) {
	m := NewMemScreen(8, 2)
	m.Script().Key(Char('s')).AfterPolls(3, Char('x')).SnapAfterPolls(2, "busy").Key(Char('e'))

	if got := m.PollEvent(true); got != (EventKey{Char('s')}) {
		t.Fatalf("first event = %#v", got)
	}
	// The work loop polls without blocking; the key arrives on the third poll.
	for i := 1; i <= 2; i++ {
		if got := m.PollEvent(false); got != nil {
			t.Fatalf("poll %d got %#v", i, got)
		}
	}
	if got := m.PollEvent(false); got != (EventKey{Char('x')}) {
		t.Fatalf("third poll = %#v", got)
	}
	// The snapshot is taken on the second poll after that and yields no event.
	m.SetCell(0, 0, "w", Style{})
	m.Show()
	if got := m.PollEvent(false); got != nil {
		t.Fatalf("got %#v", got)
	}
	if got := m.Snapshot("busy"); got != "" {
		t.Fatalf("snapshot taken too early: %q", got)
	}
	if got := m.PollEvent(false); got != nil {
		t.Fatalf("got %#v", got)
	}
	if got := m.Snapshot("busy"); got != "w\n" {
		t.Fatalf("snapshot = %q", got)
	}
	if got := m.PollEvent(true); got != (EventKey{Char('e')}) {
		t.Fatalf("last event = %#v", got)
	}
}

func TestMemScreenDryScriptPanics(t *testing.T) {
	m := NewMemScreen(8, 2)
	defer func() {
		r := recover()
		if r == nil {
			t.Fatalf("a blocking poll on an empty script must panic")
		}
		if msg, ok := r.(string); !ok || !strings.Contains(msg, "script") {
			t.Fatalf("unexpected panic value %#v", r)
		}
	}()
	m.PollEvent(true)
}

func TestMemScreenWorkItemReachedByBlockingPollPanics(t *testing.T) {
	m := NewMemScreen(8, 2)
	m.Script().AfterPolls(2, Char('x'))
	defer func() {
		if recover() == nil {
			t.Fatalf("a blocking poll must not skip an item meant for a work loop")
		}
	}()
	m.PollEvent(true)
}

func TestMemScreenCursorAndSuspend(t *testing.T) {
	m := NewMemScreen(8, 2)
	if _, _, on := m.Cursor(); on {
		t.Errorf("cursor starts hidden")
	}
	m.ShowCursor(3, 1)
	if x, y, on := m.Cursor(); x != 3 || y != 1 || !on {
		t.Errorf("Cursor() = %d, %d, %v", x, y, on)
	}
	m.HideCursor()
	if _, _, on := m.Cursor(); on {
		t.Errorf("cursor should be hidden")
	}

	if err := m.Suspend(); err != nil {
		t.Fatal(err)
	}
	if !m.Suspended() {
		t.Errorf("Suspended() = false")
	}
	if err := m.Resume(); err != nil {
		t.Fatal(err)
	}
	if m.Suspended() || m.Suspends != 1 || m.Resumes != 1 {
		t.Errorf("suspend bookkeeping: %v %d %d", m.Suspended(), m.Suspends, m.Resumes)
	}
	m.Sync()
	if m.Syncs != 1 {
		t.Errorf("Syncs = %d", m.Syncs)
	}
}

func TestScriptDoRunsACallbackWhenTheProgramWaits(t *testing.T) {
	m := NewMemScreen(10, 2)
	var log []string
	m.Script().
		Key(Char('a')).
		Do(func() { log = append(log, "between a and b") }).
		Key(Char('b'))

	if ev := m.PollEvent(false); ev != nil || len(log) != 0 {
		t.Fatalf("a poll that does not wait must not reach the script: %v, %v", ev, log)
	}
	if ev := m.PollEvent(true); ev != (EventKey{Key: Char('a')}) || len(log) != 0 {
		t.Fatalf("first key = %v, log = %v", ev, log)
	}
	if ev := m.PollEvent(true); ev != (EventKey{Key: Char('b')}) {
		t.Fatalf("second key = %v", ev)
	}
	if len(log) != 1 {
		t.Errorf("the callback ran %d times, want once, before the second key", len(log))
	}
	if !m.ScriptDone() {
		t.Errorf("script not consumed")
	}
}
