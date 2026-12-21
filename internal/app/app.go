// Part of go-commander.
// SPDX-License-Identifier: GPL-3.0-or-later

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

	exit func(code int) // ends the process; tests put their own here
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
	if s.exit == nil {
		s.exit = os.Exit
	}
}

const usage = `Usage: ` + Name + ` [options] [directory [other directory]]

A file manager with two panels. The left panel shows the first directory and
the right panel the second. A directory that is not given is the current one.

Options:
      --skin FILE     take the colours and lines from a skin file
      --keymap FILE   take the keys from a keymap file
  -h, --help          show this help and exit
  -V, --version       show the version and exit

  Skin and keymap files are the ones Midnight Commander uses. What they say
  about things this program does not have is ignored.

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
  cursor if none is marked.

  Esc followed by a digit is the function key with that number (Esc 0 is
  F10), and Esc followed by another key is Alt with that key. Esc on its own
  takes effect after half a second; press it twice to have it at once.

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
	var skinFile, keymapFile string
	options := true
	rest := args[min(1, len(args)):]
	for i := 0; i < len(rest); i++ {
		arg := rest[i]
		name, value, hasValue := strings.Cut(arg, "=")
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
		case name == "--skin" || name == "--keymap":
			if !hasValue {
				if i++; i == len(rest) {
					return fail("option %s needs the name of a file", name)
				}
				value = rest[i]
			}
			if name == "--skin" {
				skinFile = value
			} else {
				keymapFile = value
			}
		default:
			return fail("unknown option %s\nTry '%s --help'.", arg, Name)
		}
	}
	if len(dirs) > 2 {
		return fail("at most two directories can be given")
	}

	look := theme.Default()
	if skinFile != "" {
		data, err := os.ReadFile(skinFile)
		if err != nil {
			return fail("%s: %s", skinFile, fsops.Reason(err))
		}
		if look, err = theme.FromSkin(data); err != nil {
			return fail("%s: %v", skinFile, err)
		}
	}

	keymap := keys.Default()
	if keymapFile != "" {
		data, err := os.ReadFile(keymapFile)
		if err != nil {
			return fail("%s: %s", keymapFile, fsops.Reason(err))
		}
		problems, err := keymap.ApplyKeymap(data)
		if err != nil {
			return fail("%s: %v", keymapFile, err)
		}
		// A keymap must not lock the user in.
		if len(keymap.Keys(keys.Quit)) == 0 {
			keymap.Bind(tty.F(10), keys.Quit)
			problems = append(problems, "no key is left to quit with, so F10 still does")
		}
		for _, problem := range problems {
			fmt.Fprintf(sys.Stderr, "%s: %s: %s\n", Name, keymapFile, problem)
		}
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
	// From here on the terminal is ours, and must be given back whatever
	// happens: when the user quits, when the program is killed, and when it
	// has a bug. After a panic the terminal comes first, or nobody could
	// read what the panic says; but a terminal that cannot be given back
	// must not keep the panic from coming out.
	//
	// The signals are watched until the terminal is back. Giving it back
	// takes a moment, and a signal that came in that moment and found nobody
	// watching would end the program with the terminal as the program keeps
	// it.
	life := watchSignals(scr, sys.exit)
	m := &manager{
		sys:    &sys,
		disp:   ui.NewDisplay(scr, look),
		keys:   keymap,
		panels: panels,
		life:   life,
	}
	func() {
		defer func() {
			if bug := recover(); bug != nil {
				giveBack(scr)
				life.stop()
				panic(bug)
			}
		}()
		m.run()
	}()
	scr.Fini()
	life.stop()

	if m.lost != nil {
		return fail("the terminal could not be taken back: %v", m.lost)
	}
	return 0
}
