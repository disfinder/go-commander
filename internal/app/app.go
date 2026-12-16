// Part of go-commander.

// Package app is the program: it reads the command line, takes over the
// terminal and runs the file manager.
package app

import (
	"fmt"
	"io"
	"os"
	"strings"
	"time"

	"github.com/disfinder/go-commander/internal/fsops"
	"github.com/disfinder/go-commander/internal/keys"
	"github.com/disfinder/go-commander/internal/panel"
	"github.com/disfinder/go-commander/internal/theme"
	"github.com/disfinder/go-commander/internal/tty"
	"github.com/disfinder/go-commander/internal/ui"
)

const (
	// Name is the name of the program.
	Name = "gocmd"
	// Version is the version of the program.
	Version = "0.1.0-dev"
)

// System is what the program needs from the world around it. A field that is
// left empty stands for the real thing; tests fill in their own.
type System struct {
	Stdout, Stderr io.Writer
	// Open takes over the terminal.
	Open func() (tty.Screen, error)
	// Getenv reads an environment variable.
	Getenv func(name string) string
	// Run runs a program on the terminal and waits until it ends. How the
	// program ended is not an error; that it could not be started is.
	Run func(argv []string) error
	// WaitEnter asks the user to press Enter, with the terminal handed back.
	WaitEnter func()
	// Now reads the clock.
	Now func() time.Time
}

func (s *System) fill() {
	if s.Stdout == nil {
		s.Stdout = os.Stdout
	}
	if s.Stderr == nil {
		s.Stderr = os.Stderr
	}
	if s.Open == nil {
		s.Open = tty.Open
	}
	if s.Getenv == nil {
		s.Getenv = os.Getenv
	}
	if s.Run == nil {
		s.Run = runProgram
	}
	if s.WaitEnter == nil {
		s.WaitEnter = waitEnter
	}
	if s.Now == nil {
		s.Now = time.Now
	}
}

const usage = `Usage: ` + Name + ` [options] [directory [other directory]]

A file manager with two panels. The left panel shows the first directory and
the right panel the second. A directory that is not given is the current one.

Options:
  -h, --help      show this help and exit
  -V, --version   show the version and exit

Keys:
  Up, Down, PgUp, PgDn, Home, End   move the cursor
  Enter, Right                      go into the directory under the cursor
  Backspace, Left                   go to the directory above
  Tab                               go to the other panel
  Insert, Space                     mark the file under the cursor
  +  -  *                           mark by pattern, unmark by pattern, invert
  F3  view the file                 F4  edit the file
  F5  copy                          F6  move or rename
  F7  make a directory              F8  delete
  F10 quit
  Ctrl-R  read the directories again     Ctrl-U  swap the panels
  Alt-.   show or hide hidden files      Ctrl-L  paint the screen afresh

  Copy, move and delete work on the marked files, or on the file under the
  cursor if none is marked. Esc followed by a digit is the function key with
  that number (Esc 0 is F10), for keyboards without function keys.

Environment:
  PAGER            the program that F3 shows a file with (default: less)
  VISUAL, EDITOR   the program that F4 edits a file with (default: vi)
`

// Main runs the program with the given command line (args[0] is the program
// name) and returns the exit code of the process.
func Main(args []string, sys System) int {
	sys.fill()
	fail := func(format string, a ...any) int {
		fmt.Fprintf(sys.Stderr, "%s: %s\n", Name, fmt.Sprintf(format, a...))
		return 1
	}

	var dirs []string
	options := true
	for _, arg := range args[min(1, len(args)):] {
		switch {
		case !options || arg == "-" || !strings.HasPrefix(arg, "-"):
			dirs = append(dirs, arg)
		case arg == "--":
			options = false
		case arg == "-V" || arg == "--version":
			fmt.Fprintf(sys.Stdout, "%s %s\n", Name, Version)
			return 0
		case arg == "-h" || arg == "--help":
			fmt.Fprint(sys.Stdout, usage)
			return 0
		default:
			return fail("unknown option %s\nTry '%s --help'.", arg, Name)
		}
	}
	if len(dirs) > 2 {
		return fail("at most two directories can be given")
	}

	// The directories are read before the terminal is taken over, so that
	// a wrong one is reported the way any command would report it.
	var panels [2]*panel.Panel
	for i := range panels {
		dir := "."
		if i < len(dirs) {
			dir = dirs[i]
		}
		p, err := panel.New(dir)
		if err != nil {
			return fail("%s: %s", dir, fsops.Reason(err))
		}
		panels[i] = p
	}

	scr, err := sys.Open()
	if err != nil {
		return fail("%v", err)
	}
	m := &manager{
		sys:    &sys,
		disp:   ui.NewDisplay(scr, theme.Default()),
		keys:   keys.Default(),
		panels: panels,
	}
	m.run()
	scr.Fini()

	if m.lost != nil {
		return fail("the terminal could not be taken back: %v", m.lost)
	}
	return 0
}
