// Part of go-commander.
// SPDX-License-Identifier: GPL-3.0-or-later

package app

import (
	"bytes"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/disfinder/go-commander/internal/fsops"
	"github.com/disfinder/go-commander/internal/text"
	"github.com/disfinder/go-commander/internal/theme"
	"github.com/disfinder/go-commander/internal/tty"
)

// stamp is the modification time of everything in a test world.
var stamp = time.Date(2026, time.March, 7, 9, 5, 0, 0, time.Local)

var (
	kUp        = tty.Named(tty.KeyUp)
	kDown      = tty.Named(tty.KeyDown)
	kEnter     = tty.Named(tty.KeyEnter)
	kEsc       = tty.Named(tty.KeyEsc)
	kTab       = tty.Named(tty.KeyTab)
	kBackspace = tty.Named(tty.KeyBackspace)
	kEnd       = tty.Named(tty.KeyEnd)
	kQuit      = tty.F(10)
)

// world is a file manager under test: a home directory with two directories
// in it, a screen that lives in memory, and a record of the programs the file
// manager ran.
//
//	~/left/docs/guide.txt   1 byte
//	~/left/a.txt            5 bytes
//	~/left/b.txt            11 bytes
//	~/right/                empty
type world struct {
	t           *testing.T
	home        string
	left, right string
	scr         *tty.MemScreen
	stdout      bytes.Buffer
	stderr      bytes.Buffer
	env         map[string]string
	ran         [][]string                // the programs that were run
	run         func(argv []string) error // what running one does; nil means it works
	waits       int                       // how often the user was asked to press Enter
	now         time.Time
	tick        time.Duration // how far the clock moves each time it is read
}

func newWorld(t *testing.T, cols, lines int) *world {
	t.Helper()
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	w := &world{
		t:     t,
		home:  home,
		left:  filepath.Join(home, "left"),
		right: filepath.Join(home, "right"),
		scr:   tty.NewMemScreen(cols, lines),
		env:   map[string]string{},
		now:   stamp,
		// A slow clock by default: every look at it is a second later, so
		// that progress is always worth showing and no program ends "at once".
		tick: time.Second,
	}
	w.write("left/docs/guide.txt", "g")
	w.write("left/a.txt", "alpha")
	w.write("left/b.txt", "hello world")
	w.mkdir("right")
	return w
}

func (w *world) path(rel string) string { return filepath.Join(w.home, filepath.FromSlash(rel)) }

// write creates a file below the home directory, and the directories above it.
func (w *world) write(rel, content string) {
	w.t.Helper()
	path := w.path(rel)
	w.mkdir(filepath.ToSlash(filepath.Dir(rel)))
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		w.t.Fatal(err)
	}
	if err := os.Chmod(path, 0o644); err != nil {
		w.t.Fatal(err)
	}
	w.touch(rel)
}

func (w *world) mkdir(rel string) {
	w.t.Helper()
	if err := os.MkdirAll(w.path(rel), 0o755); err != nil {
		w.t.Fatal(err)
	}
	w.touch(rel)
}

// touch gives a file, and the directories above it up to the home directory,
// the time all test files have.
func (w *world) touch(rel string) {
	w.t.Helper()
	for ; rel != "." && rel != "/"; rel = filepath.ToSlash(filepath.Dir(rel)) {
		if err := os.Chtimes(w.path(rel), stamp, stamp); err != nil {
			w.t.Fatal(err)
		}
	}
}

// file returns the content of a file below the home directory, or "<none>".
func (w *world) file(rel string) string {
	data, err := os.ReadFile(w.path(rel))
	if err != nil {
		return "<none>"
	}
	return string(data)
}

func (w *world) exists(rel string) bool {
	_, err := os.Lstat(w.path(rel))
	return err == nil
}

func (w *world) system() System {
	return System{
		Stdout: &w.stdout,
		Stderr: &w.stderr,
		Open:   func() (tty.Screen, error) { return w.scr, nil },
		Getenv: func(name string) string { return w.env[name] },
		Run: func(argv []string) error {
			w.ran = append(w.ran, argv)
			if w.run != nil {
				return w.run(argv)
			}
			return nil
		},
		WaitEnter: func() { w.waits++ },
		Now: func() time.Time {
			w.now = w.now.Add(w.tick)
			return w.now
		},
	}
}

// start runs the file manager on the two directories until it ends, which
// the script must make it do.
func (w *world) start(args ...string) int {
	w.t.Helper()
	if args == nil {
		args = []string{w.left, w.right}
	}
	code := Main(append([]string{Name}, args...), w.system())
	if !w.scr.ScriptDone() {
		w.t.Errorf("the program ended before the script did")
	}
	return code
}

// snap returns the screen as it was at a snapshot of the script, in the
// form that Unix gives it: see asOnUnix.
func (w *world) snap(name string) string {
	w.t.Helper()
	s := w.scr.Snapshot(name)
	if s == "" {
		w.t.Fatalf("the script never reached the snapshot %q", name)
	}
	return asOnUnix(s)
}

// windowsLooks are the two things that Windows shows differently in what the
// tests look at: every file may be written by everyone, as far as the file
// system says, and paths are written with the other stroke.
var windowsLooks = strings.NewReplacer(
	"-rw-rw-rw-", "-rw-r--r--",
	"drwxrwxrwx", "drwxr-xr-x",
	` \ `, ` \ `, // a stroke on its own is not part of a path
	`\`, "/",
)

// asOnUnix returns a screen text as Unix would show it, so that one picture
// serves all systems. Nothing changes the width of a line.
func asOnUnix(screen string) string {
	if runtime.GOOS != "windows" {
		return screen
	}
	return windowsLooks.Replace(screen)
}

// line returns line n of a screen text; a negative n counts from the end.
func line(screen string, n int) string {
	lines := strings.Split(screen, "\n")
	if n < 0 {
		n += len(lines)
	}
	if n < 0 || n >= len(lines) {
		return ""
	}
	return lines[n]
}

// status returns the status line of a screen text: the last line but one.
func status(screen string) string { return line(screen, -2) }

// half returns the left (0) or right (1) half of a screen text.
func half(screen string, side int) string {
	var out []string
	for _, l := range strings.Split(screen, "\n") {
		r := []rune(l)
		mid := 40
		switch {
		case side == 0 && len(r) > mid:
			r = r[:mid]
		case side == 1 && len(r) > mid:
			r = r[mid:]
		case side == 1:
			r = nil
		}
		out = append(out, string(r))
	}
	return strings.Join(out, "\n")
}

func wantScreen(t *testing.T, screen, picture string) {
	t.Helper()
	if want := strings.Trim(picture, "\n"); screen != want {
		t.Errorf("the screen shows\n%s\nwant\n%s", screen, want)
	}
}

// block returns the non-empty lines between the first and the last line of a
// screen text that hold a box corner, cut to the box: a dialog, whatever is
// drawn around it.
func dialog(t *testing.T, screen, title string) string {
	t.Helper()
	lines := strings.Split(screen, "\n")
	for y, l := range lines {
		x := strings.Index(l, "╭ "+title+" ")
		if x < 0 {
			continue
		}
		left := len([]rune(l[:x]))
		width := len([]rune(l[x:]))
		if end := strings.Index(l[x:], "╮"); end >= 0 {
			width = len([]rune(l[x:][:end])) + 1
		}
		var out []string
		for _, l := range lines[y:] {
			r := []rune(l)
			if len(r) < left+width {
				break
			}
			out = append(out, string(r[left:left+width]))
			if r[left] == '╰' {
				return strings.Join(out, "\n")
			}
		}
	}
	t.Fatalf("no dialog %q on the screen:\n%s", title, screen)
	return ""
}

func wantDialog(t *testing.T, screen, title, picture string) {
	t.Helper()
	if got, want := dialog(t, screen, title), strings.Trim(picture, "\n"); got != want {
		t.Errorf("the dialog is\n%s\nwant\n%s", got, want)
	}
}

func contains(t *testing.T, screen string, wants ...string) {
	t.Helper()
	for _, want := range wants {
		if !strings.Contains(screen, want) {
			t.Errorf("the screen lacks %q:\n%s", want, screen)
		}
	}
}

// containsFold is contains without regard to capitals. It is for texts that
// come from the operating system, which each system spells its own way.
func containsFold(t *testing.T, screen string, wants ...string) {
	t.Helper()
	for _, want := range wants {
		if !strings.Contains(strings.ToLower(screen), strings.ToLower(want)) {
			t.Errorf("the screen lacks %q:\n%s", want, screen)
		}
	}
}

func TestStartScreen(t *testing.T) {
	w := newWorld(t, 80, 12)
	w.scr.Script().Snap("start").Key(kQuit)
	if code := w.start(); code != 0 {
		t.Errorf("exit code %d, stderr %q", code, w.stderr.String())
	}
	wantScreen(t, w.snap("start"), `
╭ ~/left ──────────────────────────────╮╭ ~/right ─────────────────────────────╮
│ Name                Size  Modified   ││ Name                Size  Modified   │
│ ../                                  ││ ../                                  │
│ docs/                     2026-03-07 ││                                      │
│ a.txt                  5  2026-03-07 ││                                      │
│ b.txt                 11  2026-03-07 ││                                      │
│                                      ││                                      │
│                                      ││                                      │
│                                      ││                                      │
╰───────────────────────────────── 1/4 ╯╰───────────────────────────────── 1/1 ╯
 Up to ~
 F3 View  F4 Edit  F5 Copy  F6 Move  F7 New dir  F8 Delete  F10 Quit`)
	if w.scr.Finis != 1 {
		t.Errorf("the terminal must be given back exactly once; Fini ran %d times", w.scr.Finis)
	}
	if w.stdout.Len() != 0 || w.stderr.Len() != 0 {
		t.Errorf("output beside the screen: %q %q", w.stdout.String(), w.stderr.String())
	}

	// The left panel has the focus.
	th := theme.Default()
	if w.scr.StyleAt(0, 0) != th.FrameActive || w.scr.StyleAt(40, 0) != th.Frame {
		t.Errorf("the left panel must look active and the right one not")
	}
	if w.scr.StyleAt(1, 11) != th.HintKey || w.scr.StyleAt(4, 11) != th.HintLabel {
		t.Errorf("the key hints are not drawn in their styles")
	}
}

func TestNavigation(t *testing.T) {
	w := newWorld(t, 80, 12)
	w.scr.Script().
		Key(kDown).Snap("on docs").
		Key(kEnter).Snap("in docs").
		Key(kDown).Snap("on guide").
		Key(kEnter).Snap("enter on a file").
		Key(kBackspace).Snap("back").
		Key(kDown, kDown, kDown, kDown).Snap("bottom").
		Key(kUp).Snap("up").
		Key(tty.Named(tty.KeyHome)).Snap("home").
		Key(tty.Named(tty.KeyEnd)).Snap("end").
		Key(tty.Named(tty.KeyLeft)).Snap("left key").
		Key(tty.Char('x'), tty.F(2), tty.CtrlKey('x')).Snap("unknown keys").
		Key(kQuit)
	w.start()

	for name, want := range map[string]string{
		"on docs":         " drwxr-xr-x  2026-03-07 09:05  docs/",
		"in docs":         " Up to ~/left",
		"on guide":        " -rw-r--r--  1 byte  2026-03-07 09:05  guide.txt",
		"enter on a file": " -rw-r--r--  1 byte  2026-03-07 09:05  guide.txt",
		"back":            " drwxr-xr-x  2026-03-07 09:05  docs/",
		"bottom":          " -rw-r--r--  11 bytes  2026-03-07 09:05  b.txt",
		"up":              " -rw-r--r--  5 bytes  2026-03-07 09:05  a.txt",
		"home":            " Up to ~",
		"end":             " -rw-r--r--  11 bytes  2026-03-07 09:05  b.txt",
		"unknown keys":    " drwxr-xr-x  2026-03-07 09:05  left/",
	} {
		if got := status(w.snap(name)); got != want {
			t.Errorf("%s: status line %q, want %q", name, got, want)
		}
	}
	contains(t, line(w.snap("in docs"), 0), "╭ ~/left/docs ─")
	contains(t, line(w.snap("back"), 0), "╭ ~/left ─")
	// The Left key goes up like Backspace: out of ~/left into the home directory.
	contains(t, line(w.snap("left key"), 0), "╭ ~ ─")
	contains(t, w.snap("left key"), " left/ ", " right/ ")
}

func TestSwitchingPanels(t *testing.T) {
	w := newWorld(t, 80, 12)
	w.write("right/r.txt", "r")
	w.scr.Script().
		Key(kTab).Snap("right").
		Key(kDown).Snap("right moved").
		Key(kTab).Snap("left again").
		Key(kTab, kQuit)
	w.start()

	if got, want := status(w.snap("right moved")), " -rw-r--r--  1 byte  2026-03-07 09:05  r.txt"; got != want {
		t.Errorf("status line %q, want %q", got, want)
	}
	contains(t, w.snap("right moved"), "─ 1/4 ╯", "─ 2/2 ╯")
	if got := status(w.snap("left again")); got != " Up to ~" {
		t.Errorf("back in the left panel the status line is %q", got)
	}
	th := theme.Default()
	if w.scr.StyleAt(0, 0) != th.Frame || w.scr.StyleAt(40, 0) != th.FrameActive {
		t.Errorf("after an odd number of Tabs the right panel must look active")
	}
}

func TestSwapPanels(t *testing.T) {
	w := newWorld(t, 80, 12)
	w.scr.Script().Key(kDown, tty.CtrlKey('u')).Snap("swapped").Key(kQuit)
	w.start()

	contains(t, line(w.snap("swapped"), 0), "╭ ~/right ─", "╮╭ ~/left ─")
	// The focus goes with its panel, and so does the cursor.
	if got := status(w.snap("swapped")); got != " drwxr-xr-x  2026-03-07 09:05  docs/" {
		t.Errorf("status line %q", got)
	}
	th := theme.Default()
	if w.scr.StyleAt(0, 0) != th.Frame || w.scr.StyleAt(40, 0) != th.FrameActive {
		t.Errorf("the panel that had the focus must keep it on its new side")
	}
}

func TestMarking(t *testing.T) {
	w := newWorld(t, 80, 12)
	w.scr.Script().
		Key(kDown, tty.Named(tty.KeyInsert), tty.Char(' ')).Snap("two").
		Key(tty.Char('*')).Snap("inverted").
		Key(tty.Char('-')).Snap("ask unmark").Key(kEnter).Snap("none").
		Key(tty.Char('+')).Snap("ask mark").Text("?.txt").Key(kEnter).Snap("pattern").
		Key(tty.Char('+')).Text("[").Key(kEnter).Snap("bad").Key(kEnter).
		Key(tty.Char('+')).Key(kEsc).Snap("cancelled").
		Key(kQuit)
	w.start()

	wantScreen(t, w.snap("two"), `
╭ ~/left ──────────────────────────────╮╭ ~/right ─────────────────────────────╮
│ Name                Size  Modified   ││ Name                Size  Modified   │
│ ../                                  ││ ../                                  │
│*docs/                     2026-03-07 ││                                      │
│*a.txt                  5  2026-03-07 ││                                      │
│ b.txt                 11  2026-03-07 ││                                      │
│                                      ││                                      │
│                                      ││                                      │
│                                      ││                                      │
╰ 2 marked, 5 bytes ────────────── 4/4 ╯╰───────────────────────────────── 1/1 ╯
 -rw-r--r--  11 bytes  2026-03-07 09:05  b.txt
 F3 View  F4 Edit  F5 Copy  F6 Move  F7 New dir  F8 Delete  F10 Quit`)
	contains(t, w.snap("inverted"), "│ docs/", "│ a.txt", "│*b.txt", "╰ 1 marked, 11 bytes ─")
	wantDialog(t, w.snap("ask mark"), "Mark", `
╭ Mark ─────────────────────────────────────────╮
│ Mark the files that match (* and ? are wild): │
│ *                                             │
│                                               │
│             [ Mark ]  [ Cancel ]              │
╰───────────────────────────────────────────────╯`)
	contains(t, w.snap("ask unmark"), "╭ Unmark ─", "Unmark the files that match", "[ Unmark ]")
	if strings.Contains(w.snap("none"), "marked") {
		t.Errorf("unmarking * left marks:\n%s", w.snap("none"))
	}
	contains(t, w.snap("pattern"), "│ docs/", "│*a.txt", "│*b.txt", "╰ 2 marked, 16 bytes ─")
	contains(t, w.snap("bad"), "╭ Cannot use the pattern ─", `"[" is not a pattern`)
	contains(t, w.snap("cancelled"), "╰ 2 marked, 16 bytes ─")
}

func TestHiddenFiles(t *testing.T) {
	w := newWorld(t, 80, 12)
	w.write("left/.secret", "s")
	w.write("right/.config", "c")
	w.scr.Script().
		Snap("hidden").
		Key(tty.AltKey('.')).Snap("shown").
		Key(tty.AltKey('.')).Snap("hidden again").
		Key(kQuit)
	w.start()

	if strings.Contains(w.snap("hidden"), ".secret") || strings.Contains(w.snap("hidden again"), ".config") {
		t.Errorf("hidden files are listed")
	}
	// Both panels follow.
	contains(t, w.snap("shown"), " .secret ", " .config ")
}

func TestCopy(t *testing.T) {
	w := newWorld(t, 80, 14)
	w.scr.Script().
		Key(kDown, kDown).
		Key(tty.F(5)).Snap("ask").
		Key(kEnter).Snap("done").
		Key(kQuit)
	w.start()

	// The other panel's directory is offered as the destination.
	ask := w.snap("ask")
	contains(t, ask, "╭ Copy ─", `│ Copy "a.txt" to:`, "│ ~/right/ ", "[ Copy ]  [ Cancel ]")
	if w.file("right/a.txt") != "alpha" || w.file("left/a.txt") != "alpha" {
		t.Errorf("after the copy: left/a.txt = %q, right/a.txt = %q", w.file("left/a.txt"), w.file("right/a.txt"))
	}
	// Both panels show the new state, and the cursor is where it was.
	contains(t, half(w.snap("done"), 1), "│ a.txt                  5  2026-03-07 │", "─ 1/2 ╯")
	if got := status(w.snap("done")); got != " -rw-r--r--  5 bytes  2026-03-07 09:05  a.txt" {
		t.Errorf("status line %q", got)
	}
	if strings.Contains(w.snap("done"), "╭ Copy") {
		t.Errorf("a dialog is still open:\n%s", w.snap("done"))
	}
}

func TestCopyToATypedName(t *testing.T) {
	sep := string(filepath.Separator)
	tests := []struct {
		name  string
		typed []tty.Key
		want  string // the copy, below the home directory
	}{
		{"a name alone is a name in the directory of the file", []tty.Key{}, "left/copy.txt"},
		{"a path from the home directory", nil, "right/tilde.txt"},
		{"a full path", nil, "right/sub/full.txt"},
		{"a directory that is not there yet", nil, "right/new/a.txt"},
		{"a path from the directory of the file", nil, "left/docs/a.txt"},
	}
	typed := []string{
		"copy.txt",
		"~" + sep + "right" + sep + "tilde.txt",
		"", // filled in below: it needs the world
		"", // the same
		"docs" + sep,
	}
	for i, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			w := newWorld(t, 80, 14)
			text := typed[i]
			switch i {
			case 2:
				text = w.path("right/sub/full.txt")
			case 3:
				text = w.path("right/new") + sep
			}
			w.scr.Script().Key(kDown, kDown, tty.F(5)).Text(text).Key(kEnter, kQuit)
			w.start()
			if got := w.file(tt.want); got != "alpha" {
				t.Errorf("typed %q: %s = %q, want the copy", text, tt.want, got)
			}
		})
	}
}

func TestCopyMarkedFiles(t *testing.T) {
	w := newWorld(t, 80, 14)
	w.scr.Script().
		Key(kDown, tty.Char(' '), tty.Char(' ')). // docs and a.txt
		Key(tty.F(5)).Snap("ask").
		Key(kEnter).Snap("done").
		Key(kQuit)
	w.start()

	contains(t, w.snap("ask"), "│ Copy 2 items to:")
	if w.file("right/docs/guide.txt") != "g" || w.file("right/a.txt") != "alpha" || w.exists("right/b.txt") {
		t.Errorf("the marked files, and only they, must be copied")
	}
	// What was copied is no longer marked.
	if strings.Contains(w.snap("done"), "marked") || strings.Contains(w.snap("done"), "│*") {
		t.Errorf("marks are left after the copy:\n%s", w.snap("done"))
	}
	contains(t, half(w.snap("done"), 1), "│ docs/", "│ a.txt")
}

func TestCopyCancelled(t *testing.T) {
	w := newWorld(t, 80, 14)
	w.scr.Script().
		Key(kDown, kDown, tty.F(5), kEsc).
		Key(tty.F(5), kTab, kTab, kEnter). // the Cancel button
		Key(tty.F(5), kBackspace, kEnter). // an empty destination
		Key(kUp, kUp, tty.F(5)).Snap("on the way up").
		Key(kQuit)
	w.start()
	if w.exists("right/a.txt") {
		t.Errorf("a cancelled copy copied")
	}
	if strings.Contains(w.snap("on the way up"), "╭ Copy") {
		t.Errorf("there is nothing to copy on the way up, yet a dialog opened")
	}
}

func TestCopyConflict(t *testing.T) {
	w := newWorld(t, 80, 16)
	w.write("right/a.txt", "old")
	w.scr.Script().
		Key(kDown, kDown).
		Key(tty.F(5), kEnter).Snap("conflict").Text("s").Snap("skipped").
		Key(tty.F(5), kEnter).Text("r").Snap("replaced").
		Key(kQuit)

	w.start()
	conflict := w.snap("conflict")
	contains(t, conflict, "╭ File exists ─", "│ ~/right/a.txt ",
		"│ Existing: 3 bytes, 2026-03-07 09:05",
		"│ New:      5 bytes, 2026-03-07 09:05",
		"[ Replace ]  [ Replace all ]  [ Skip ]  [ Skip all ]  [ Stop ]")
	contains(t, half(w.snap("skipped"), 1), "│ a.txt                  3 ")
	contains(t, half(w.snap("replaced"), 1), "│ a.txt                  5 ")
	if w.file("right/a.txt") != "alpha" {
		t.Errorf("right/a.txt = %q", w.file("right/a.txt"))
	}
}

func TestCopyConflictAnswersForAll(t *testing.T) {
	for key, want := range map[rune][2]string{
		'a': {"alpha", "hello world"}, // replace all
		'k': {"old a", "old b"},       // skip all
		't': {"old a", "old b"},       // stop
	} {
		w := newWorld(t, 80, 16)
		w.write("right/a.txt", "old a")
		w.write("right/b.txt", "old b")
		w.scr.Script().
			Key(kDown, kDown, tty.Char(' '), tty.Char(' ')).
			Key(tty.F(5), kEnter).Key(tty.Char(key)).
			Key(kQuit)
		w.start()
		if got := [2]string{w.file("right/a.txt"), w.file("right/b.txt")}; got != want {
			t.Errorf("answer %c: the files hold %q, want %q", key, got, want)
		}
	}
}

func TestMove(t *testing.T) {
	w := newWorld(t, 80, 14)
	w.scr.Script().
		Key(kDown, kDown).
		Key(tty.F(6)).Snap("ask").
		Key(kEnter).Snap("done").
		Key(kQuit)
	w.start()

	contains(t, w.snap("ask"), "╭ Move ─", `│ Move "a.txt" to:`, "[ Move ]  [ Cancel ]")
	if w.exists("left/a.txt") || w.file("right/a.txt") != "alpha" {
		t.Errorf("after the move: left/a.txt exists=%v, right/a.txt = %q", w.exists("left/a.txt"), w.file("right/a.txt"))
	}
	contains(t, half(w.snap("done"), 0), "─ 3/3 ╯")
	contains(t, half(w.snap("done"), 1), "│ a.txt ")
}

func TestRename(t *testing.T) {
	w := newWorld(t, 80, 14)
	w.scr.Script().
		Key(kDown, kDown).
		Key(tty.F(6)).Text("zebra.txt").Key(kEnter).Snap("done").
		Key(kQuit)
	w.start()

	if w.exists("left/a.txt") || w.file("left/zebra.txt") != "alpha" {
		t.Errorf("the file was not renamed")
	}
	// The cursor follows the file to its new name.
	if got := status(w.snap("done")); got != " -rw-r--r--  5 bytes  2026-03-07 09:05  zebra.txt" {
		t.Errorf("status line %q", got)
	}
}

func TestMakeDirectory(t *testing.T) {
	w := newWorld(t, 80, 14)
	sep := string(filepath.Separator)
	w.scr.Script().
		Key(tty.F(7)).Snap("ask").Text("new").Key(kEnter).Snap("made").
		Key(tty.F(7)).Text("deep"+sep+"er").Key(kEnter).Snap("nested").
		Key(tty.F(7)).Text("a.txt").Key(kEnter).Snap("failed").Key(kEnter).
		Key(tty.F(7), kEsc).
		Key(tty.F(7), kEnter). // no name
		Key(kQuit)
	w.start()

	wantDialog(t, w.snap("ask"), "New directory", `
╭ New directory ───────────────────────────╮
│ Name of the new directory:               │
│                                          │
│                                          │
│          [ Create ]  [ Cancel ]          │
╰──────────────────────────────────────────╯`)
	for _, dir := range []string{"left/new", "left/deep/er"} {
		if info, err := os.Stat(w.path(dir)); err != nil || !info.IsDir() {
			t.Errorf("%s was not created", dir)
		}
	}
	// The cursor goes to the new directory, or to the top of what was made.
	contains(t, status(w.snap("made")), "  new/")
	contains(t, status(w.snap("nested")), "  deep/")
	// Why it cannot be created, each system says in its own words.
	err := os.MkdirAll(w.path("left/a.txt"), 0o777)
	if err == nil {
		t.Fatalf("a directory was made where a file is")
	}
	contains(t, w.snap("failed"), "╭ Cannot create the directory ", "│ ~/left/a.txt ", "│ "+fsops.Reason(err)+" ")
	if w.file("left/a.txt") != "alpha" {
		t.Errorf("the file that was in the way was harmed")
	}
}

func TestDelete(t *testing.T) {
	w := newWorld(t, 80, 14)
	w.scr.Script().
		Key(kDown, kDown).
		Key(tty.F(8)).Snap("ask file").Key(kEsc).Snap("kept").
		Key(tty.F(8), kTab, kEnter). // the Cancel button
		Key(tty.F(8)).Text("c").     // its letter
		Key(tty.F(8), kEnter).Snap("file gone").
		Key(kUp).
		Key(tty.F(8)).Snap("ask dir").Text("d").Snap("dir gone").
		Key(kQuit)
	w.start()

	wantDialog(t, w.snap("ask file"), "Delete", `
╭ Delete ────────────────╮
│ Delete "a.txt"?        │
│                        │
│ [ Delete ]  [ Cancel ] │
╰────────────────────────╯`)
	contains(t, w.snap("kept"), "│ a.txt ")
	wantDialog(t, w.snap("ask dir"), "Delete", `
╭ Delete ─────────────────────────────────────────╮
│ Delete "docs"?                                  │
│ The directory is deleted with everything in it. │
│                                                 │
│             [ Delete ]  [ Cancel ]              │
╰─────────────────────────────────────────────────╯`)
	if w.exists("left/a.txt") || w.exists("left/docs") || w.file("left/b.txt") != "hello world" {
		t.Errorf("after the deletes: a.txt exists=%v, docs exists=%v, b.txt = %q",
			w.exists("left/a.txt"), w.exists("left/docs"), w.file("left/b.txt"))
	}
	contains(t, half(w.snap("file gone"), 0), "─ 3/3 ╯")
	contains(t, half(w.snap("dir gone"), 0), "─ 2/2 ╯")
}

func TestDeleteMarkedFiles(t *testing.T) {
	w := newWorld(t, 80, 14)
	w.scr.Script().
		Key(kDown, tty.Char(' '), tty.Char(' ')).
		Key(tty.F(8)).Snap("ask").Key(kEnter).Snap("gone").
		Key(kQuit)
	w.start()

	wantDialog(t, w.snap("ask"), "Delete", `
╭ Delete ──────────────────────────────────────────╮
│ Delete 2 items?                                  │
│ Directories are deleted with everything in them. │
│                                                  │
│              [ Delete ]  [ Cancel ]              │
╰──────────────────────────────────────────────────╯`)
	if w.exists("left/docs") || w.exists("left/a.txt") || !w.exists("left/b.txt") {
		t.Errorf("the marked files, and only they, must be deleted")
	}
	contains(t, half(w.snap("gone"), 0), "─ 2/2 ╯")
}

func TestDeleteALinkToADirectoryDoesNotWarnAboutItsContents(t *testing.T) {
	w := newWorld(t, 80, 14)
	if err := os.Symlink(w.path("left/docs"), w.path("left/zz-link")); err != nil {
		t.Skipf("symbolic links are not available: %v", err)
	}
	// A link to a directory stands with the directories: after docs.
	w.scr.Script().Key(kDown, kDown, tty.F(8)).Snap("ask").Key(kEnter, kQuit)
	w.start()

	contains(t, w.snap("ask"), `Delete "zz-link"?`)
	if strings.Contains(w.snap("ask"), "everything in it") {
		t.Errorf("deleting a link deletes only the link, so there is nothing to warn about:\n%s", w.snap("ask"))
	}
	if w.exists("left/zz-link") || w.file("left/docs/guide.txt") != "g" {
		t.Errorf("the link must go and what it points to must stay")
	}
}

func TestView(t *testing.T) {
	w := newWorld(t, 80, 12)
	w.scr.Script().
		Key(tty.F(3)).        // on the way up: nothing to view
		Key(kDown, tty.F(3)). // a directory: nothing to view
		Key(kDown, tty.F(3)). // a.txt
		Key(kQuit)
	w.start()

	viewer := "less"
	if runtime.GOOS == "windows" {
		viewer = "more"
	}
	if want := [][]string{{viewer, w.path("left/a.txt")}}; !reflect.DeepEqual(w.ran, want) {
		t.Errorf("ran %q, want %q", w.ran, want)
	}
	// The program has the terminal while it runs, and the screen is painted
	// afresh when it is back.
	if w.scr.Suspends != 1 || w.scr.Resumes != 1 || w.scr.Syncs < 1 {
		t.Errorf("Suspend ran %d times, Resume %d, Sync %d", w.scr.Suspends, w.scr.Resumes, w.scr.Syncs)
	}
	if w.waits != 0 {
		t.Errorf("after a viewer that ran for a while there is nothing to wait for")
	}
}

func TestViewWaitsWhenTheViewerEndsAtOnce(t *testing.T) {
	// A viewer that only prints would have its output wiped off the screen
	// before anyone could read it.
	w := newWorld(t, 80, 12)
	w.tick = time.Millisecond
	w.env["PAGER"] = "cat"
	w.scr.Script().Key(kDown, kDown, tty.F(3), kQuit)
	w.start()
	if w.waits != 1 {
		t.Errorf("the user was asked to press Enter %d times, want once", w.waits)
	}
}

// viaShell is how a command from the environment is run where there is a
// shell: as a piece of shell, with the file as its argument.
func viaShell(command, file string) []string {
	if runtime.GOOS == "windows" || runtime.GOOS == "plan9" {
		return append(strings.Fields(command), file)
	}
	return []string{"sh", "-c", command + ` "$@"`, "sh", file}
}

func TestViewerAndEditorFromTheEnvironment(t *testing.T) {
	tests := []struct {
		name string
		env  map[string]string
		key  tty.Key
		want string // the command; empty for the built-in one
	}{
		{"PAGER names the viewer", map[string]string{"PAGER": "most"}, tty.F(3), "most"},
		{"PAGER may hold options", map[string]string{"PAGER": "bat --plain -n"}, tty.F(3), "bat --plain -n"},
		{"blanks around it do not count", map[string]string{"PAGER": "  most  "}, tty.F(3), "most"},
		{"EDITOR names the editor", map[string]string{"EDITOR": "nano"}, tty.F(4), "nano"},
		{"VISUAL comes before EDITOR", map[string]string{"EDITOR": "ed", "VISUAL": "emacs -nw"}, tty.F(4), "emacs -nw"},
		{"a path with a blank in it can be quoted", map[string]string{"EDITOR": `"/Applications/Sublime Text.app/subl" -w`}, tty.F(4),
			`"/Applications/Sublime Text.app/subl" -w`},
		{"a blank variable counts as not set", map[string]string{"EDITOR": "  ", "VISUAL": ""}, tty.F(4), ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			w := newWorld(t, 80, 12)
			w.env = tt.env
			w.scr.Script().Key(kDown, kDown, tt.key, kQuit)
			w.start()
			file := w.path("left/a.txt")
			want := viaShell(tt.want, file)
			if tt.want == "" {
				want = []string{"vi", file}
				if runtime.GOOS == "windows" {
					want[0] = "notepad"
				}
			}
			if len(w.ran) != 1 || !reflect.DeepEqual(w.ran[0], want) {
				t.Errorf("ran %q, want %q", w.ran, want)
			}
		})
	}
}

// The real thing: an editor in a directory with a blank in its name, given
// with an option, gets the option and the file as two arguments.
func TestRunProgramThroughTheShell(t *testing.T) {
	if runtime.GOOS == "windows" || runtime.GOOS == "plan9" || runtime.GOOS == "js" || runtime.GOOS == "wasip1" {
		t.Skip("needs a shell")
	}
	dir := filepath.Join(t.TempDir(), "My Tools")
	if err := os.Mkdir(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	out := filepath.Join(dir, "seen")
	script := "#!/bin/sh\nfor arg in \"$@\"; do echo \"[$arg]\" >>'" + out + "'; done\n"
	if err := os.WriteFile(filepath.Join(dir, "ed"), []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	file := filepath.Join(dir, "a file; with $odd `name`.txt")

	if err := runProgram(viaShell(`"`+filepath.Join(dir, "ed")+`" --wait`, file)); err != nil {
		t.Fatal(err)
	}
	seen, _ := os.ReadFile(out)
	if want := "[--wait]\n[" + file + "]\n"; string(seen) != want {
		t.Errorf("the editor saw %q, want %q", seen, want)
	}

	// A command the shell cannot find is an error, not a program that ran.
	// (The shell's own complaint goes nowhere, to keep the test output clean.)
	stderr := os.Stderr
	if null, err := os.OpenFile(os.DevNull, os.O_WRONLY, 0); err == nil {
		os.Stderr = null
		defer func() { os.Stderr = stderr; null.Close() }()
	}
	err := runProgram(viaShell("no-such-program-for-gocmd", file))
	if err == nil || !strings.Contains(err.Error(), "127") {
		t.Errorf("a command that does not exist: error %v", err)
	}
	// A program that ran and failed is its own business.
	if err := runProgram(viaShell("false", file)); err != nil {
		t.Errorf("a program that ended with an error status: %v", err)
	}
}

func notFound(name string) error {
	return &exec.Error{Name: name, Err: exec.ErrNotFound}
}

func TestViewFallsBackToAnotherViewer(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("there the list of viewers has one entry")
	}
	w := newWorld(t, 80, 12)
	w.run = func(argv []string) error {
		if argv[0] == "less" {
			return notFound("less")
		}
		return nil
	}
	w.scr.Script().Key(kDown, kDown, tty.F(3)).Snap("after").Key(kQuit)
	w.start()

	file := w.path("left/a.txt")
	if want := [][]string{{"less", file}, {"more", file}}; !reflect.DeepEqual(w.ran, want) {
		t.Errorf("ran %q, want %q", w.ran, want)
	}
	if strings.Contains(w.snap("after"), "Cannot") {
		t.Errorf("an error is shown although a viewer ran:\n%s", w.snap("after"))
	}
}

func TestViewerThatFailsForAnotherReasonIsNotReplaced(t *testing.T) {
	w := newWorld(t, 80, 14)
	w.run = func(argv []string) error { return errors.New("exec format error") }
	w.scr.Script().Key(kDown, kDown, tty.F(3)).Snap("failed").Key(kEnter, kQuit)
	w.start()
	if len(w.ran) != 1 {
		t.Errorf("ran %q: only a program that is not installed is a reason to try the next one", w.ran)
	}
	contains(t, w.snap("failed"), "╭ Cannot run the viewer ", "exec format error")
}

func TestEditorThatEndsAtOnceIsNotWaitedFor(t *testing.T) {
	// An editor that hands the file to a window of its own ends at once,
	// and there is nothing on the terminal to read.
	w := newWorld(t, 80, 12)
	w.tick = time.Millisecond
	w.scr.Script().Key(kDown, kDown, tty.F(4), kQuit)
	w.start()
	if len(w.ran) != 1 || w.waits != 0 {
		t.Errorf("ran %d programs and asked for Enter %d times, want 1 and 0", len(w.ran), w.waits)
	}
}

func TestProgramThatCannotBeRun(t *testing.T) {
	w := newWorld(t, 80, 14)
	w.env["PAGER"] = "no-such-pager"
	w.env["EDITOR"] = "no-such-editor --wait"
	w.run = func(argv []string) error { return notFound(argv[0]) }
	w.scr.Script().
		Key(kDown, kDown).
		Key(tty.F(3)).Snap("viewer").Key(kEnter).
		Key(tty.F(4)).Snap("editor").Key(kEnter).
		Key(kQuit)
	w.start()

	contains(t, w.snap("viewer"), "╭ Cannot run the viewer ─", "│ no-such-pager ", "PAGER")
	contains(t, w.snap("editor"), "╭ Cannot run the editor ─", "│ no-such-editor --wait ", "EDITOR")
	// A program the user named is not replaced by another one.
	if len(w.ran) != 2 {
		t.Errorf("ran %q, want one try for each", w.ran)
	}
	if w.scr.Suspends != w.scr.Resumes {
		t.Errorf("the terminal was handed over %d times and taken back %d times", w.scr.Suspends, w.scr.Resumes)
	}
}

// unwilling is a screen whose terminal cannot be handed over, or cannot be
// taken back.
type unwilling struct {
	*tty.MemScreen
	suspend, resume error
}

func (u unwilling) Suspend() error {
	if u.suspend != nil {
		return u.suspend
	}
	return u.MemScreen.Suspend()
}

func (u unwilling) Resume() error {
	if u.resume != nil {
		return u.resume
	}
	return u.MemScreen.Resume()
}

func TestTerminalThatCannotBeHandedOver(t *testing.T) {
	w := newWorld(t, 80, 14)
	sys := w.system()
	sys.Open = func() (tty.Screen, error) {
		return unwilling{MemScreen: w.scr, suspend: errors.New("the terminal says no")}, nil
	}
	w.scr.Script().Key(kDown, kDown, tty.F(3)).Snap("refused").Key(kEnter, kQuit)
	if code := Main([]string{Name, w.left, w.right}, sys); code != 0 {
		t.Errorf("exit code %d", code)
	}
	contains(t, w.snap("refused"), "╭ Cannot run the viewer ─", "The terminal could not be handed over.", "the terminal says no")
	if len(w.ran) != 0 {
		t.Errorf("ran %q although the terminal could not be handed over", w.ran)
	}
}

// Without its terminal the program can only end, and say why.
func TestTerminalThatCannotBeTakenBack(t *testing.T) {
	w := newWorld(t, 80, 14)
	sys := w.system()
	sys.Open = func() (tty.Screen, error) {
		return unwilling{MemScreen: w.scr, resume: errors.New("the terminal is gone")}, nil
	}
	w.scr.Script().Key(kDown, kDown, tty.F(4))
	if code := Main([]string{Name, w.left, w.right}, sys); code != 1 {
		t.Errorf("exit code %d, want 1", code)
	}
	if got := w.stderr.String(); !strings.Contains(got, "the terminal could not be taken back: the terminal is gone") {
		t.Errorf("stderr %q", got)
	}
	if len(w.ran) != 1 || w.scr.Finis != 1 {
		t.Errorf("ran %d programs, gave the terminal back %d times; want 1 and 1", len(w.ran), w.scr.Finis)
	}
}

func TestEditShowsWhatTheEditorDid(t *testing.T) {
	w := newWorld(t, 80, 12)
	w.run = func(argv []string) error {
		return os.WriteFile(argv[len(argv)-1], []byte(strings.Repeat("x", 300)), 0o644)
	}
	w.scr.Script().Key(kDown, kDown, tty.F(4)).Snap("after").Key(kQuit)
	w.start()
	contains(t, w.snap("after"), "│ a.txt                300 ")
}

func TestReload(t *testing.T) {
	w := newWorld(t, 80, 12)
	w.scr.Script().
		Do(func() { w.write("left/c.txt", "c"); w.write("right/d.txt", "d") }).
		Snap("stale").
		Key(tty.CtrlKey('r')).Snap("fresh").
		Key(tty.CtrlKey('l')).
		Key(kQuit)
	w.start()

	if strings.Contains(w.snap("stale"), "c.txt") {
		t.Errorf("the panel changed without being asked")
	}
	contains(t, w.snap("fresh"), "│ c.txt ", "│ d.txt ")
	if w.scr.Syncs != 1 {
		t.Errorf("Ctrl-L must repaint the whole screen once; Sync ran %d times", w.scr.Syncs)
	}
}

func TestProgressIsShownWhileCopying(t *testing.T) {
	w := newWorld(t, 80, 16)
	w.scr.Script().
		Key(kDown, tty.Char(' '), tty.Char(' '), tty.Char(' ')).
		Key(tty.F(5), kEnter).
		SnapAfterPolls(5, "busy").
		Snap("done").
		Key(kQuit)
	w.start()

	busy := w.snap("busy")
	contains(t, busy, "╭ Copying ─", "│ ~/left/a.txt ", "│ to ~/right/a.txt ", "Esc stops", "│ 1 file, 1 byte ")
	if strings.Contains(w.snap("done"), "Copying") {
		t.Errorf("the progress box is still there when the copy is done:\n%s", w.snap("done"))
	}
	if w.file("right/b.txt") != "hello world" {
		t.Errorf("the copy did not finish")
	}
}

func TestQuickWorkShowsNoProgress(t *testing.T) {
	w := newWorld(t, 80, 16)
	w.tick = time.Millisecond
	w.scr.Script().
		Key(kDown, tty.Char(' '), tty.Char(' '), tty.Char(' ')).
		Key(tty.F(5), kEnter).
		SnapAfterPolls(5, "busy").
		Key(kQuit)
	w.start()
	if strings.Contains(w.snap("busy"), "Copying") {
		t.Errorf("a box flashed up for work that took no time:\n%s", w.snap("busy"))
	}
	if w.file("right/b.txt") != "hello world" {
		t.Errorf("the copy did not finish")
	}
}

func TestStoppingACopy(t *testing.T) {
	for answer, finished := range map[string]bool{"s": false, "c": true, "\x1b": true} {
		w := newWorld(t, 80, 16)
		w.scr.Script().
			Key(kDown, tty.Char(' '), tty.Char(' '), tty.Char(' ')).
			Key(tty.F(5), kEnter).
			AfterPolls(4, kEsc). // docs and its file are done, a.txt is next
			Snap("ask")
		if answer == "\x1b" {
			w.scr.Script().Key(kEsc)
		} else {
			w.scr.Script().Text(answer)
		}
		w.scr.Script().Snap("after").Key(kQuit)
		w.start()

		// The question stands alone: the progress box steps aside for it.
		if strings.Contains(w.snap("ask"), "Copying") {
			t.Errorf("the progress box shows behind the question:\n%s", w.snap("ask"))
		}
		wantDialog(t, w.snap("ask"), "Stop", `
╭ Stop ──────────────────╮
│ Stop copying?          │
│                        │
│ [ Stop ]  [ Continue ] │
╰────────────────────────╯`)
		if w.file("right/docs/guide.txt") != "g" {
			t.Errorf("answer %q: what was copied before the stop must stay", answer)
		}
		if got := w.exists("right/a.txt") && w.exists("right/b.txt"); got != finished {
			t.Errorf("answer %q: the copy finished=%v, want %v", answer, got, finished)
		}
		// What was not copied stays marked, so that the copy can be taken up again.
		if marked := strings.Contains(w.snap("after"), "marked"); marked == finished {
			t.Errorf("answer %q: marks left=%v:\n%s", answer, marked, w.snap("after"))
		}
	}
}

func TestOnlyEscapeInterruptsACopy(t *testing.T) {
	w := newWorld(t, 80, 16)
	w.scr.Script().
		Key(kDown, tty.Char(' '), tty.Char(' '), tty.Char(' ')).
		Key(tty.F(5), kEnter).
		AfterPolls(2, tty.Char('x')).
		AfterPolls(1, kEnter).
		AfterPolls(1, tty.F(8)).
		Snap("after").
		Key(kQuit)
	w.start()
	if w.file("right/a.txt") != "alpha" || w.file("right/b.txt") != "hello world" || w.file("right/docs/guide.txt") != "g" {
		t.Errorf("keys pressed during the copy kept it from finishing")
	}
	if strings.Contains(w.snap("after"), "╭ Stop") || strings.Contains(w.snap("after"), "╭ Delete") {
		t.Errorf("a key pressed during the copy opened a dialog:\n%s", w.snap("after"))
	}
}

func TestFailureWhileCopying(t *testing.T) {
	if runtime.GOOS == "windows" || os.Getuid() == 0 {
		t.Skip("needs a file that cannot be read")
	}
	w := newWorld(t, 80, 16)
	if err := os.Chmod(w.path("left/a.txt"), 0); err != nil {
		t.Fatal(err)
	}
	w.scr.Script().
		Key(kDown, kDown, tty.Char(' '), tty.Char(' ')).
		Key(tty.F(5), kEnter).Snap("failed").Text("s").Snap("after").
		Key(kQuit)
	w.start()

	contains(t, w.snap("failed"), "╭ Cannot copy ─", "│ ~/left/a.txt ",
		"[ Retry ]  [ Skip ]  [ Skip all ]  [ Stop ]")
	containsFold(t, w.snap("failed"), "│ permission denied ")
	if w.exists("right/a.txt") || w.file("right/b.txt") != "hello world" {
		t.Errorf("the file that failed must be left out and the next one copied")
	}
	// The file that was not copied stays marked.
	contains(t, w.snap("after"), "│*a.txt", "│ b.txt", "╰ 1 marked")
}

func TestDirectoryThatCannotBeOpened(t *testing.T) {
	if runtime.GOOS == "windows" || os.Getuid() == 0 {
		t.Skip("needs a directory that cannot be read")
	}
	w := newWorld(t, 80, 14)
	locked := w.path("left/docs")
	if err := os.Chmod(locked, 0); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.Chmod(locked, 0o755) })
	w.scr.Script().Key(kDown, kEnter).Snap("failed").Key(kEnter).Snap("after").Key(kQuit)
	w.start()

	contains(t, w.snap("failed"), "╭ Cannot open the directory ╮", "│ ~/left/docs ", "[ OK ]")
	containsFold(t, w.snap("failed"), "│ permission denied ")
	contains(t, line(w.snap("after"), 0), "╭ ~/left ─")
}

func TestScreenSizes(t *testing.T) {
	w := newWorld(t, 80, 12)
	s := w.scr.Script()
	for _, size := range [][2]int{{20, 5}, {5, 2}, {1, 1}, {0, 0}, {200, 3}, {3, 60}, {40, 10}} {
		s.Resize(size[0], size[1]).Key(kDown, tty.F(8), kEsc, tty.F(7), kEsc, kUp)
	}
	s.Snap("small").Key(kQuit)
	if code := w.start(); code != 0 {
		t.Errorf("exit code %d", code)
	}
	// On a narrow screen the hints that do not fit are left out whole.
	if got, want := line(w.snap("small"), -1), " F3 View  F4 Edit  F5 Copy  F6 Move"; got != want {
		t.Errorf("hints on 40 columns: %q, want %q", got, want)
	}
}

func TestLongNamesInTheStatusLine(t *testing.T) {
	w := newWorld(t, 60, 12)
	w.write("left/a-rather-long-name-for-a-file-of-this-kind.tar.gz", "x")
	w.scr.Script().Key(kDown, kDown).Snap("long").Key(kQuit)
	w.start()
	got := status(w.snap("long"))
	if want := " -rw-r--r--  1 byte  2026-03-07 09:05  a-rather-long-na….gz"; got != want {
		t.Errorf("status line %q, want %q", got, want)
	}
}

func TestLinkInTheStatusLine(t *testing.T) {
	w := newWorld(t, 80, 12)
	if err := os.Symlink("docs", w.path("left/zz-link")); err != nil {
		t.Skipf("symbolic links are not available: %v", err)
	}
	w.scr.Script().Key(kDown, kDown).Snap("link").Key(kQuit)
	w.start()
	contains(t, status(w.snap("link")), "  zz-link/ -> docs")
}

// gone is a screen whose terminal has gone away.
type gone struct{ *tty.MemScreen }

func (gone) PollEvent(bool) tty.Event { return nil }

func TestTerminalGoesAway(t *testing.T) {
	w := newWorld(t, 80, 12)
	sys := w.system()
	sys.Open = func() (tty.Screen, error) { return gone{w.scr}, nil }
	if code := Main([]string{Name, w.left, w.right}, sys); code != 0 {
		t.Errorf("exit code %d", code)
	}
	if w.scr.Finis != 1 {
		t.Errorf("Fini ran %d times", w.scr.Finis)
	}
}

func TestDirectoriesFromTheCommandLine(t *testing.T) {
	t.Run("none: both panels show the working directory", func(t *testing.T) {
		w := newWorld(t, 80, 12)
		t.Chdir(w.left)
		w.scr.Script().Snap("start").Key(kQuit)
		w.start([]string{}...)
		contains(t, line(w.snap("start"), 0), "╭ ~/left ─", "╮╭ ~/left ─")
	})
	t.Run("one: the other panel shows the working directory", func(t *testing.T) {
		w := newWorld(t, 80, 12)
		t.Chdir(w.right)
		w.scr.Script().Snap("start").Key(kQuit)
		w.start(filepath.Join(w.left, "docs"))
		contains(t, line(w.snap("start"), 0), "╭ ~/left/docs ─", "╮╭ ~/right ─")
	})
	t.Run("relative names", func(t *testing.T) {
		w := newWorld(t, 80, 12)
		t.Chdir(w.home)
		w.scr.Script().Snap("start").Key(kQuit)
		w.start("left", "right")
		contains(t, line(w.snap("start"), 0), "╭ ~/left ─", "╮╭ ~/right ─")
	})
	t.Run("after two dashes a name may start with one", func(t *testing.T) {
		w := newWorld(t, 80, 12)
		w.mkdir("-odd")
		t.Chdir(w.home)
		w.scr.Script().Snap("start").Key(kQuit)
		if code := w.start("--", "-odd"); code != 0 {
			t.Errorf("exit code %d, stderr %q", code, w.stderr.String())
		}
		contains(t, line(w.snap("start"), 0), "╭ ~/-odd ─")
	})
}

func TestBadCommandLines(t *testing.T) {
	w := newWorld(t, 80, 12)
	opened := false
	sys := w.system()
	sys.Open = func() (tty.Screen, error) { opened = true; return w.scr, nil }

	tests := []struct {
		name string
		args []string
		want string // in the error message
	}{
		{"a directory that is not there", []string{filepath.Join(w.home, "missing")}, "missing"},
		{"a file", []string{w.path("left/a.txt")}, "a.txt"},
		{"three directories", []string{w.left, w.right, w.home}, "two directories"},
		{"an unknown option", []string{"--frobnicate"}, "--frobnicate"},
	}
	for _, tt := range tests {
		w.stderr.Reset()
		if code := Main(append([]string{Name}, tt.args...), sys); code != 1 {
			t.Errorf("%s: exit code %d, want 1", tt.name, code)
		}
		if !strings.Contains(w.stderr.String(), tt.want) || !strings.HasPrefix(w.stderr.String(), Name+": ") {
			t.Errorf("%s: stderr %q, want a message that names %q", tt.name, w.stderr.String(), tt.want)
		}
	}
	if opened {
		t.Errorf("the terminal was taken over although the command line was wrong")
	}
}

func TestVersionAndHelp(t *testing.T) {
	for _, flag := range []string{"--version", "-V"} {
		w := newWorld(t, 80, 12)
		if code := w.start(flag); code != 0 || w.stdout.String() != Name+" "+Version+"\n" || w.stderr.Len() != 0 {
			t.Errorf("%s: exit code %d, stdout %q, stderr %q", flag, code, w.stdout.String(), w.stderr.String())
		}
	}
	for _, flag := range []string{"--help", "-h"} {
		w := newWorld(t, 80, 12)
		if code := w.start(flag); code != 0 {
			t.Errorf("%s: exit code %d", flag, code)
		}
		for _, want := range []string{"Usage: " + Name, "--version", "--help", "F5", "PAGER", "EDITOR"} {
			if !strings.Contains(w.stdout.String(), want) {
				t.Errorf("%s: the help lacks %q:\n%s", flag, want, w.stdout.String())
			}
		}
	}
}

func TestNoTerminal(t *testing.T) {
	w := newWorld(t, 80, 12)
	sys := w.system()
	sys.Open = func() (tty.Screen, error) { return nil, tty.ErrNoTerminal }
	if code := Main([]string{Name, w.left}, sys); code != 1 {
		t.Errorf("exit code %d, want 1", code)
	}
	if want := fmt.Sprintf("%s: %v\n", Name, tty.ErrNoTerminal); w.stderr.String() != want {
		t.Errorf("stderr %q, want %q", w.stderr.String(), want)
	}

	sys.Open = func() (tty.Screen, error) { return nil, errors.New("boom") }
	w.stderr.Reset()
	if code := Main([]string{Name, w.left}, sys); code != 1 || !strings.Contains(w.stderr.String(), "boom") {
		t.Errorf("exit code %d, stderr %q", code, w.stderr.String())
	}
}

const testSkin = `
[skin]
description = app test
[core]
_default_ = black;lightgray
selected = white;blue
marked = red
[dialog]
_default_ = white;magenta
[buttonbar]
hotkey = yellow;black
button = black;cyan
[filehighlight]
directory = blue;;bold
[Lines]
horiz = =
vert = !
lefttop = +
righttop = +
leftbottom = +
rightbottom = +
`

func TestSkinOption(t *testing.T) {
	for _, form := range []string{"two words", "one word"} {
		w := newWorld(t, 80, 12)
		w.write("my.ini", testSkin)
		args := []string{"--skin", w.path("my.ini"), w.left, w.right}
		if form == "one word" {
			args = []string{"--skin=" + w.path("my.ini"), w.left, w.right}
		}
		w.scr.Script().Snap("start").Key(kDown, tty.F(8)).Snap("dialog").Key(kEsc, kQuit)
		if code := w.start(args...); code != 0 {
			t.Fatalf("%s: exit code %d, stderr %q", form, code, w.stderr.String())
		}

		// The lines of the skin, and its colours.
		contains(t, line(w.snap("start"), 0), "+ ~/left ====", "=++ ~/right ===")
		contains(t, line(w.snap("start"), 3), "! docs/")
		lightgray, blue, black := tty.Palette(7), tty.Palette(4), tty.Palette(0)
		for name, check := range map[string]struct {
			x, y int
			want tty.Style
		}{
			"the frame":               {0, 0, tty.Style{Fg: black, Bg: lightgray}},
			"an empty row":            {5, 8, tty.Style{Fg: black, Bg: lightgray}},
			"the cursor":              {5, 3, tty.Style{Fg: tty.Palette(15), Bg: blue}},
			"a file":                  {5, 4, tty.Style{Fg: black, Bg: lightgray}},
			"a key in the hints":      {1, 11, tty.Style{Fg: tty.Palette(11), Bg: black}},
			"a label in the hints":    {4, 11, tty.Style{Fg: black, Bg: tty.Palette(6)}},
			"the way up, a directory": {5, 2, tty.Style{Fg: blue, Bg: lightgray, Attrs: tty.AttrBold}},
		} {
			if got := w.scr.StyleAt(check.x, check.y); got != check.want {
				t.Errorf("%s: %s has style %+v, want %+v", form, name, got, check.want)
			}
		}
		contains(t, w.snap("dialog"), "+ Delete ====")
	}
}

func TestSkinOptionErrors(t *testing.T) {
	w := newWorld(t, 80, 12)
	w.write("bad.ini", "[core]\nselected = blak;cyan\n")
	opened := false
	sys := w.system()
	sys.Open = func() (tty.Screen, error) { opened = true; return w.scr, nil }

	// How the system says that a file is not there.
	_, missing := os.ReadFile(w.path("missing.ini"))
	notThere := fsops.Reason(missing)

	tests := []struct {
		name string
		args []string
		want []string // all in the error message
	}{
		{"a file that is not there", []string{"--skin", w.path("missing.ini")}, []string{"missing.ini", notThere}},
		{"a file with a mistake", []string{"--skin", w.path("bad.ini")}, []string{"bad.ini", "[core] selected", `"blak"`}},
		{"no file name", []string{"--skin"}, []string{"--skin", "file"}},
		{"no keymap name", []string{w.left, "--keymap"}, []string{"--keymap", "file"}},
		{"a keymap that is not there", []string{"--keymap=" + w.path("missing.keymap")}, []string{"missing.keymap", notThere}},
		{"a keymap with a mistake", []string{"--keymap", w.path("bad.ini") + "x"}, []string{"bad.inix"}},
	}
	for _, tt := range tests {
		w.stderr.Reset()
		if code := Main(append([]string{Name}, tt.args...), sys); code != 1 {
			t.Errorf("%s: exit code %d, want 1", tt.name, code)
		}
		for _, want := range tt.want {
			// The reason is in the words of the operating system.
			if !strings.Contains(strings.ToLower(w.stderr.String()), strings.ToLower(want)) {
				t.Errorf("%s: stderr %q lacks %q", tt.name, w.stderr.String(), want)
			}
		}
	}
	if opened {
		t.Errorf("the terminal was taken over although an option was wrong")
	}
}

func TestKeymapOption(t *testing.T) {
	w := newWorld(t, 80, 12)
	w.write("my.keymap", `
[filemanager]
Quit = q
Copy = ctrl-y
Delete = f8; hyper-d
Help = f3
[panel]
Down = j; down
`)
	w.scr.Script().
		Key(tty.F(10)). // no longer quits
		Key(tty.F(3)).  // belongs to something this program does not have: nothing happens
		Key(tty.Char('j'), tty.Char('j')).Snap("moved").
		Key(tty.CtrlKey('y')).Snap("copy").Key(kEsc).
		Key(tty.Char('q'))
	if code := w.start("--keymap", w.path("my.keymap"), w.left, w.right); code != 0 {
		t.Fatalf("exit code %d, stderr %q", code, w.stderr.String())
	}

	contains(t, status(w.snap("moved")), "a.txt")
	contains(t, w.snap("copy"), `Copy "a.txt" to:`)
	// The hints show the keys that are bound now; an action without a key
	// has no hint.
	if got, want := line(w.snap("moved"), -1), " F4 Edit  Ctrl-Y Copy  F6 Move  F7 New dir  F8 Delete  q Quit"; got != want {
		t.Errorf("hints: %q, want %q", got, want)
	}
	if len(w.ran) != 0 {
		t.Errorf("F3 ran %q although the keymap gave the key away", w.ran)
	}
	// What could not be read is said, with the file and the place.
	want := Name + ": " + w.path("my.keymap") + ": [filemanager] Delete: key name \"hyper-d\": \"hyper\" is not a modifier (ctrl, alt, shift)\n"
	if got := w.stderr.String(); got != want {
		t.Errorf("stderr %q, want %q", got, want)
	}
}

func TestKeymapThatLeavesNoWayOut(t *testing.T) {
	w := newWorld(t, 80, 12)
	w.write("trap.keymap", "[filemanager]\nQuit =\n")
	w.scr.Script().Snap("start").Key(kQuit)
	if code := w.start("--keymap", w.path("trap.keymap"), w.left, w.right); code != 0 {
		t.Fatalf("exit code %d", code)
	}
	contains(t, line(w.snap("start"), -1), "F10 Quit")
	contains(t, w.stderr.String(), "trap.keymap", "F10")
}

// The list on the screen can be older than what is on the disk. Delete asks
// about the list, so it must not go ahead when the two disagree on what
// would be deleted: here a file has become a directory with files in it.
func TestDeleteWhenTheDiskNoLongerMatchesTheList(t *testing.T) {
	w := newWorld(t, 80, 14)
	w.scr.Script().
		Key(kDown, kDown). // a.txt
		Do(func() {
			if err := os.Remove(w.path("left/a.txt")); err != nil {
				t.Fatal(err)
			}
			w.write("left/a.txt/precious.txt", "p")
		}).
		Key(tty.F(8)).Snap("stale").Key(kEnter).Snap("fresh").
		Key(tty.F(8)).Snap("ask").Key(kEsc).
		Key(kQuit)
	w.start()

	contains(t, w.snap("stale"), "╭ Not deleted ", "changed")
	if strings.Contains(w.snap("stale"), "[ Delete ]") {
		t.Errorf("the program offers to delete what it has not shown:\n%s", w.snap("stale"))
	}
	if w.file("left/a.txt/precious.txt") != "p" {
		t.Fatalf("the directory that took the file's place was deleted")
	}
	// The list is brought up to date, and then the question is the right one.
	contains(t, w.snap("fresh"), "│ a.txt/ ")
	contains(t, w.snap("ask"), `Delete "a.txt"?`, "The directory is deleted with everything in it.")
}

// The question stays on the screen for as long as the user thinks about it,
// and it is about the list as well. What changes in that time is not deleted
// either: the job itself looks at each file once more before it deletes it.
func TestDeleteWhenTheDiskChangesWhileTheQuestionIsOpen(t *testing.T) {
	w := newWorld(t, 80, 14)
	w.scr.Script().
		Key(kDown, kDown, tty.F(8)). // a.txt
		Do(func() {
			if err := os.Remove(w.path("left/a.txt")); err != nil {
				t.Fatal(err)
			}
			w.write("left/a.txt/precious.txt", "p")
		}).
		Snap("ask").Key(kEnter).Snap("refused").Text("s").Snap("fresh").
		Key(kQuit)
	w.start()

	contains(t, w.snap("ask"), `Delete "a.txt"?`)
	if w.file("left/a.txt/precious.txt") != "p" {
		t.Fatalf("the directory that took the file's place while the question was open was deleted")
	}
	contains(t, w.snap("refused"), "╭ Cannot delete ", "a.txt", "it has become a directory since the list was read")
	contains(t, w.snap("fresh"), "│ a.txt/ ")
}

// A file that cannot be examined has not changed. The user is asked as usual
// and is then told why the file cannot be deleted. To say that the list is
// out of date would be wrong, and wrong again at every try.
func TestDeleteWhereFilesCannotBeExamined(t *testing.T) {
	if runtime.GOOS == "windows" || os.Getuid() == 0 {
		t.Skip("needs a directory that can be listed but not searched")
	}
	w := newWorld(t, 80, 14)
	if err := os.Chmod(w.left, 0o444); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.Chmod(w.left, 0o755) })
	w.scr.Script().
		Key(kDown, kDown, tty.F(8)).Snap("ask").Key(kEnter).Snap("why").Text("t").
		Key(kQuit)
	w.start()

	contains(t, w.snap("ask"), `Delete "a.txt"?`)
	containsFold(t, w.snap("why"), "Cannot delete", "a.txt", "permission denied")
}

func TestDeleteWhenTheFileIsGoneAlready(t *testing.T) {
	w := newWorld(t, 80, 14)
	w.scr.Script().
		Key(kDown, kDown).
		Do(func() { os.Remove(w.path("left/a.txt")) }).
		Key(tty.F(8)).Snap("stale").Key(kEnter).Snap("fresh").
		Key(kQuit)
	w.start()
	contains(t, w.snap("stale"), "╭ Not deleted ")
	if strings.Contains(w.snap("fresh"), "a.txt") || w.file("left/b.txt") != "hello world" {
		t.Errorf("the list still shows the file, or another file was deleted in its place:\n%s", w.snap("fresh"))
	}
}

func TestTypedPathsAreTrimmed(t *testing.T) {
	// A blank in front of a path would make it a name in the directory of
	// the panel: a directory called " ", with the rest of the path in it.
	w := newWorld(t, 80, 14)
	w.scr.Script().
		Key(kDown, kDown, tty.F(5)).Text("  " + w.path("right/copy.txt") + " ").Key(kEnter).
		Key(tty.F(7)).Text(" spaced ").Key(kEnter).
		Key(kQuit)
	w.start()
	if w.file("right/copy.txt") != "alpha" {
		t.Errorf("the copy did not go where the path says")
	}
	// The names are read from the directory itself: asking whether " " is
	// there gives a wrong yes on a system that drops blanks at the end of
	// a name.
	entries, err := os.ReadDir(w.left)
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, e := range entries {
		names = append(names, e.Name())
	}
	if want := []string{"a.txt", "b.txt", "docs", "spaced"}; !reflect.DeepEqual(names, want) {
		t.Errorf("the directory holds %q, want %q: no blanks around the new name, and no directory named blank", names, want)
	}
}

func TestMakeDirectoryElsewhereLeavesTheCursorAlone(t *testing.T) {
	w := newWorld(t, 80, 14)
	sep := string(filepath.Separator)
	w.scr.Script().
		Key(kDown, kDown).
		Key(tty.F(7)).Text(".." + sep + "right" + sep + "made").Key(kEnter).Snap("made").
		Key(kQuit)
	w.start()
	if !w.exists("right/made") {
		t.Fatalf("the directory was not made")
	}
	if got := status(w.snap("made")); got != " -rw-r--r--  5 bytes  2026-03-07 09:05  a.txt" {
		t.Errorf("the cursor moved: status line %q", got)
	}
	contains(t, half(w.snap("made"), 1), "│ made/ ")
}

// On a terminal set up for East Asian text many characters are two columns
// wide that are one elsewhere: the lines of frames, the ellipsis. The screen
// must still add up.
func TestScreenWhereLineCharactersAreWide(t *testing.T) {
	before := text.EastAsianWidth()
	text.UseEastAsianWidth(true)
	t.Cleanup(func() { text.UseEastAsianWidth(before) })

	w := newWorld(t, 80, 14)
	w.write("left/a-rather-long-name-for-a-file-of-this-kind.tar.gz", "x")
	w.scr.Script().
		Key(kDown, kDown).Snap("start").
		Key(tty.F(5)).Snap("dialog").Key(kEnter).Snap("copied").
		Key(kQuit)
	w.start()

	start := w.snap("start")
	contains(t, line(start, 0), "+ ~/left ---", "-++ ~/right ---")
	// The name that does not fit is cut with the ellipsis, which is wide
	// here, and the row still ends where the frame is.
	contains(t, start, "|", Ellipsis)
	for name, screen := range map[string]string{"start": start, "dialog": w.snap("dialog"), "copied": w.snap("copied")} {
		for y, l := range strings.Split(screen, "\n") {
			if text.Width(l) > 80 {
				t.Errorf("%s: line %d is %d columns wide", name, y, text.Width(l))
			}
			if y >= 1 && y <= 10 && name != "dialog" {
				cells := cellsOf(l)
				if len(cells) != 80 || cells[0] != "|" || cells[39] != "|" || cells[40] != "|" || cells[79] != "|" {
					t.Errorf("%s: line %d does not have the frames where they belong: %q", name, y, l)
				}
			}
		}
	}
	contains(t, w.snap("dialog"), "+ Copy ---", "[ Copy ]  [ Cancel ]")
	if w.file("right/a-rather-long-name-for-a-file-of-this-kind.tar.gz") != "x" {
		t.Errorf("the copy did not happen")
	}
}

// Ellipsis is the mark for text that was cut.
const Ellipsis = text.Ellipsis

// cellsOf splits a line of the screen into what each column shows; the second
// column of a wide character shows "".
func cellsOf(line string) []string {
	var cells []string
	for rest := line; rest != ""; {
		cluster, width, r := text.NextCluster(rest)
		rest = r
		cells = append(cells, cluster)
		for i := 1; i < width; i++ {
			cells = append(cells, "")
		}
	}
	return cells
}
