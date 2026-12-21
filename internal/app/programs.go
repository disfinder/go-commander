// Part of go-commander.
// SPDX-License-Identifier: GPL-3.0-or-later

package app

import (
	"bufio"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"runtime"
	"slices"
	"strings"
	"time"

	"github.com/disfinder/go-commander/internal/fsops"
	"github.com/disfinder/go-commander/internal/ui"
)

// quickExit is how soon a viewer must end for it to have only printed the
// file: a person needs longer than this to look and quit. What the viewer
// printed would be wiped off the screen at once, so the user is asked to
// press Enter first.
const quickExit = 250 * time.Millisecond

// program is a command that can be run on a file.
type program struct {
	name string   // as the user knows it
	argv []string // what is run; the file is added at the end
}

// hasShell reports whether this system has the shell that the environment
// variables for the pager and the editor are written for.
func hasShell() bool { return runtime.GOOS != "windows" && runtime.GOOS != "plan9" }

// programs returns the commands to try for a task, in order. A command that
// one of the environment variables names is the only one tried: what the
// user chose is not replaced by something else.
//
// Such a variable holds a piece of shell, as it does for git, man and many
// others: it may carry options, and a path with a blank in it can be quoted.
// So it is given to the shell, with the file as its argument. Where there is
// no such shell it is split at blanks.
func (m *manager) programs(defaults []string, variables ...string) []program {
	for _, variable := range variables {
		value := strings.TrimSpace(m.sys.Getenv(variable))
		switch {
		case value == "":
			continue
		case hasShell():
			return []program{{value, []string{"sh", "-c", value + ` "$@"`, "sh"}}}
		}
		return []program{{value, strings.Fields(value)}}
	}
	var out []program
	for _, name := range defaults {
		out = append(out, program{name, []string{name}})
	}
	return out
}

// viewable returns the path of the file under the cursor if it is something
// a viewer or an editor can open: a file, or a link to one.
func (m *manager) viewable() (path string, ok bool) {
	p := m.here()
	e := p.Current()
	if e == nil || e.Dir || !(e.Mode.IsRegular() || e.Mode&fs.ModeSymlink != 0) {
		return "", false
	}
	return p.Path(*e), true
}

// view shows the file under the cursor with the user's pager.
func (m *manager) view() {
	defaults := []string{"less", "more"}
	if runtime.GOOS == "windows" {
		defaults = []string{"more"}
	}
	if path, ok := m.viewable(); ok {
		m.hand("viewer", "PAGER", m.programs(defaults, "PAGER"), path, true)
	}
}

// edit opens the file under the cursor in the user's editor.
func (m *manager) edit() {
	defaults := []string{"vi"}
	if runtime.GOOS == "windows" {
		defaults = []string{"notepad"}
	}
	if path, ok := m.viewable(); ok {
		m.hand("editor", "EDITOR", m.programs(defaults, "VISUAL", "EDITOR"), path, false)
	}
}

// hand hands the terminal to a program that works on a file, and takes it
// back when the program ends. The programs are tried in order until one can
// be started. kind and variable are for the message if none can.
func (m *manager) hand(kind, variable string, programs []program, file string, pause bool) {
	scr := m.disp.Screen

	// Ctrl-C is for the program that has the terminal now, not for us. The
	// keys send signals for as long as the terminal is not raw, so this
	// holds from before it is handed over until it has been taken back.
	m.life.lent.Store(true)
	if err := scr.Suspend(); err != nil {
		m.life.lent.Store(false)
		ui.Message(m.disp, true, "Cannot run the "+kind, "The terminal could not be handed over.", err.Error())
		return
	}
	var tried program
	var err error
	for _, tried = range programs {
		started := m.sys.Now()
		err = m.sys.Run(append(slices.Clone(tried.argv), file))
		if err == nil && pause && m.sys.Now().Sub(started) < quickExit {
			m.sys.WaitEnter()
		}
		if !errors.Is(err, exec.ErrNotFound) {
			break
		}
	}
	resumeErr := scr.Resume()
	m.life.lent.Store(false)
	if resumeErr != nil {
		// Without a terminal there is nothing left to do but end.
		m.lost, m.quit = resumeErr, true
		return
	}
	m.disp.Draw()
	scr.Sync() // the program has written all over the screen

	m.reload() // the file may have changed, or others with it
	if err != nil {
		ui.Message(m.disp, true, "Cannot run the "+kind,
			tried.name,
			fsops.Reason(err),
			"",
			"Set "+variable+" to choose another "+kind+".")
	}
}

// runProgram is System.Run for real: it runs a program on the terminal the
// file manager was started on.
func runProgram(argv []string) error {
	cmd := exec.Command(argv[0], argv[1:]...)
	cmd.Stdin, cmd.Stdout, cmd.Stderr = os.Stdin, os.Stdout, os.Stderr

	// Ctrl-C typed while the program runs reaches us too. That it does not
	// end the file manager is seen to where signals are watched (lifeline).
	err := cmd.Run()
	if exit := (*exec.ExitError)(nil); errors.As(err, &exit) {
		// 126 and 127 are how a shell says that it could not run what it
		// was given. From anything else they are ordinary exit codes.
		viaShell := len(argv) > 1 && argv[0] == "sh" && argv[1] == "-c"
		if code := exit.ExitCode(); viaShell && (code == 126 || code == 127) {
			return fmt.Errorf("the shell could not run it (exit status %d)", code)
		}
		return nil // it ran; how it ended is its own business
	}
	return err
}

// waitEnter is System.WaitEnter for real.
func waitEnter() {
	fmt.Fprintf(os.Stdout, "\nPress Enter to go back to %s. ", Name)
	bufio.NewReader(os.Stdin).ReadString('\n')
}
