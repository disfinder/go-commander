// Part of go-commander.
// SPDX-License-Identifier: GPL-3.0-or-later

package app

import (
	"io/fs"
	"path/filepath"

	"github.com/disfinder/go-commander/internal/format"
	"github.com/disfinder/go-commander/internal/fsops"
	"github.com/disfinder/go-commander/internal/keys"
	"github.com/disfinder/go-commander/internal/panel"
	"github.com/disfinder/go-commander/internal/text"
	"github.com/disfinder/go-commander/internal/theme"
	"github.com/disfinder/go-commander/internal/tty"
	"github.com/disfinder/go-commander/internal/ui"
)

// manager is the file manager: two panels side by side, a line that
// describes the file under the cursor, and a line of key hints.
type manager struct {
	sys    *System
	disp   *ui.Display
	keys   *keys.Map
	panels [2]*panel.Panel
	active int // the index of the panel that has the focus
	life   *lifeline

	quit bool
	lost error // why the terminal could not be taken back after a program ran
}

// here returns the panel that has the focus, there the other one.
func (m *manager) here() *panel.Panel  { return m.panels[m.active] }
func (m *manager) there() *panel.Panel { return m.panels[1-m.active] }

// run handles keys until the user quits or the terminal goes away.
func (m *manager) run() {
	m.disp.Push(m)
	defer m.disp.Pop()
	for !m.quit {
		k, ok := m.disp.ReadKey()
		if !ok {
			return
		}
		m.do(m.keys.Lookup(k))
	}
}

// do carries out an action.
func (m *manager) do(action keys.Action) {
	p := m.here()
	switch action {
	case keys.Quit:
		m.quit = true

	case keys.CursorUp:
		p.Move(-1)
	case keys.CursorDown:
		p.Move(1)
	case keys.PageUp:
		p.PageUp()
	case keys.PageDown:
		p.PageDown()
	case keys.First:
		p.First()
	case keys.Last:
		p.Last()
	case keys.Open:
		m.open()
	case keys.Parent:
		if err := p.Up(); err != nil {
			m.alert("Cannot open the directory", filepath.Dir(p.Dir), err)
		}

	case keys.SwitchPanel:
		m.active = 1 - m.active
	case keys.SwapPanels:
		// The focus stays with its panel.
		m.panels[0], m.panels[1] = m.panels[1], m.panels[0]
		m.active = 1 - m.active
	case keys.Reload:
		m.reload()
	case keys.Redraw:
		m.disp.Draw()
		m.disp.Screen.Sync()
	case keys.ToggleHidden:
		show := !p.ShowHidden
		for _, each := range m.panels {
			each.ShowHidden = show
		}
		m.reload()

	case keys.ToggleMark:
		p.ToggleMark()
	case keys.MarkPattern:
		m.markPattern(true)
	case keys.UnmarkPattern:
		m.markPattern(false)
	case keys.InvertMarks:
		p.InvertMarks()

	case keys.View:
		m.view()
	case keys.Edit:
		m.edit()
	case keys.Copy:
		m.transfer(fsops.Copying)
	case keys.Move:
		m.transfer(fsops.Moving)
	case keys.MakeDir:
		m.makeDir()
	case keys.Delete:
		m.delete()
	}
}

// open goes into the directory under the cursor.
func (m *manager) open() {
	p := m.here()
	e := p.Current()
	if e == nil {
		return
	}
	target := p.Path(*e)
	if e.Parent {
		target = filepath.Dir(p.Dir)
	}
	if _, err := p.Open(); err != nil {
		m.alert("Cannot open the directory", target, err)
	}
}

// reload reads the directories of both panels again.
func (m *manager) reload() {
	for _, p := range m.panels {
		if err := p.Reload(); err != nil {
			m.alert("Cannot read the directory", p.Dir, err)
		}
	}
}

// short returns a path as it is shown to the user: with "~" for the home
// directory. What the user types is read the same way (see resolve).
func (m *manager) short(path string) string {
	return panel.Tilde(path, m.here().Home)
}

// alert tells the user that something could not be done to a file, and why.
func (m *manager) alert(title, path string, err error) {
	ui.Message(m.disp, true, title, m.short(path), fsops.Reason(err))
}

// hints are the actions shown in the bottom line, with their names there.
// The keys come from the key map, so the line is right whatever is bound.
var hints = []struct {
	action keys.Action
	label  string
}{
	{keys.View, "View"},
	{keys.Edit, "Edit"},
	{keys.Copy, "Copy"},
	{keys.Move, "Move"},
	{keys.MakeDir, "New dir"},
	{keys.Delete, "Delete"},
	{keys.Quit, "Quit"},
}

// Draw implements ui.Layer.
func (m *manager) Draw(c tty.Canvas, th *theme.Theme) {
	w, h := c.Size()
	left := w / 2
	m.panels[0].Draw(c.Sub(tty.Rect{W: left, H: h - 2}), th, m.active == 0)
	m.panels[1].Draw(c.Sub(tty.Rect{X: left, W: w - left, H: h - 2}), th, m.active == 1)
	c.Text(1, h-2, m.status(w-2), th.Status)

	// A hint that does not fit is left out whole, with all that follow.
	bar := c.Sub(tty.Rect{X: 1, Y: h - 1, W: w - 1, H: 1})
	width, _ := bar.Size()
	x := 0
	for _, hint := range hints {
		bound := m.keys.Keys(hint.action)
		if len(bound) == 0 {
			continue
		}
		key := bound[0].String()
		if x+text.Width(key)+1+text.Width(hint.label) > width {
			break
		}
		x = bar.Text(x, 0, key, th.HintKey)
		x = bar.Text(x+1, 0, hint.label, th.HintLabel) + 2
	}
}

// status describes the file under the cursor in at most width columns: its
// permissions, its size, its date and its full name. If the line is too
// long, the name gives way, from its middle.
func (m *manager) status(width int) string {
	p := m.here()
	e := p.Current()
	switch {
	case e == nil:
		return ""
	case e.Parent:
		return text.Truncate("Up to "+panel.Tilde(filepath.Dir(p.Dir), p.Home), width)
	}

	details := e.Mode.String()
	if e.Mode.IsRegular() {
		details += "  " + format.Bytes(e.Size)
	}
	if when := format.DateTime(e.ModTime); when != "" {
		details += "  " + when
	}
	name := e.Name
	if e.Dir {
		name += "/"
	}
	if e.Mode&fs.ModeSymlink != 0 {
		name += " -> " + e.Target
	}

	const least = 8 // columns the name is worth showing in
	if room := width - text.Width(details) - 2; room >= least {
		return details + "  " + text.TruncateMiddle(name, room)
	}
	return text.Truncate(details+"  "+name, width)
}
