// Part of go-commander.

// Package app is the program entry point: it reads the command line, takes
// over the terminal and runs the user interface.
package app

import (
	"fmt"
	"io"
	"strings"

	"github.com/disfinder/go-commander/internal/tty"
)

const (
	// Name is the name of the program.
	Name = "gocmd"
	// Version is the version of the program.
	Version = "0.1.0-dev"
)

// OpenFunc takes over a terminal. Main receives it as a parameter so that
// tests can hand in a screen that lives in memory.
type OpenFunc func() (tty.Screen, error)

const usage = `Usage: ` + Name + ` [options] [directory] [other directory]

Options:
  -h, --help      show this help and exit
  -V, --version   show the version and exit
`

// Main runs the program with the given command line (args[0] is the program
// name) and returns the process exit code.
func Main(args []string, stdout, stderr io.Writer, open OpenFunc) int {
	for _, arg := range args[min(1, len(args)):] {
		switch arg {
		case "-V", "--version":
			fmt.Fprintf(stdout, "%s %s\n", Name, Version)
			return 0
		case "-h", "--help":
			fmt.Fprint(stdout, usage)
			return 0
		}
		if strings.HasPrefix(arg, "-") {
			fmt.Fprintf(stderr, "%s: unknown option %s\nTry '%s --help'.\n", Name, arg, Name)
			return 1
		}
	}

	scr, err := open()
	if err != nil {
		fmt.Fprintf(stderr, "%s: %v\n", Name, err)
		return 1
	}
	defer scr.Fini()

	return run(scr)
}

// run is the user interface. For now it is a placeholder that proves the
// terminal layer: a frame that follows the terminal size, until F10 is pressed.
func run(scr tty.Screen) int {
	draw(scr)
	for {
		switch ev := scr.PollEvent(true).(type) {
		case nil:
			return 0 // the terminal is gone
		case tty.EventResize:
			draw(scr)
		case tty.EventKey:
			if ev.Key == tty.F(10) {
				return 0
			}
		}
	}
}

func draw(scr tty.Screen) {
	c := tty.NewCanvas(scr)
	w, h := c.Size()
	whole := tty.Rect{W: w, H: h}
	c.Fill(whole, ' ', tty.Style{})
	c.Box(whole, tty.BorderRound, tty.Style{})

	for i, line := range []string{
		Name + " " + Version,
		fmt.Sprintf("%dx%d", w, h),
		"F10 quits",
	} {
		c.Text(max((w-len(line))/2, 1), h/2-1+i, line, tty.Style{})
	}
	scr.HideCursor()
	scr.Show()
}
