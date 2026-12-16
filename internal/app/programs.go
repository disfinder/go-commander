// Part of go-commander.

package app

import (
	"bufio"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"os/signal"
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

// commands returns the commands to try for a task, in order. A command that
// one of the environment variables names is the only one tried: what the
// user chose is not replaced by something else.
func (m *manager) commands(defaults []string, variables ...string) [][]string {
	for _, variable := range variables {
		if command := strings.Fields(m.sys.Getenv(variable)); len(command) > 0 {
			return [][]string{command}
		}
	}
	var out [][]string
	for _, name := range defaults {
		out = append(out, []string{name})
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
		m.hand("viewer", "PAGER", m.commands(defaults, "PAGER"), path, true)
	}
}

// edit opens the file under the cursor in the user's editor.
func (m *manager) edit() {
	defaults := []string{"vi"}
	if runtime.GOOS == "windows" {
		defaults = []string{"notepad"}
	}
	if path, ok := m.viewable(); ok {
		m.hand("editor", "EDITOR", m.commands(defaults, "VISUAL", "EDITOR"), path, false)
	}
}

// hand hands the terminal to a program that works on a file, and takes it
// back when the program ends. The commands are tried in order until one can
// be started. kind and variable are for the message if none can.
func (m *manager) hand(kind, variable string, commands [][]string, file string, pause bool) {
	scr := m.disp.Screen
	if err := scr.Suspend(); err != nil {
		ui.Message(m.disp, true, "Cannot run the "+kind, "The terminal could not be handed over.", err.Error())
		return
	}

	var command []string
	var err error
	for _, command = range commands {
		started := m.sys.Now()
		err = m.sys.Run(append(slices.Clone(command), file))
		if err == nil && pause && m.sys.Now().Sub(started) < quickExit {
			m.sys.WaitEnter()
		}
		if !errors.Is(err, exec.ErrNotFound) {
			break
		}
	}

	if resumeErr := scr.Resume(); resumeErr != nil {
		// Without a terminal there is nothing left to do but end.
		m.lost, m.quit = resumeErr, true
		return
	}
	m.disp.Draw()
	scr.Sync() // the program has written all over the screen

	m.reload() // the file may have changed, or others with it
	if err != nil {
		ui.Message(m.disp, true, "Cannot run the "+kind,
			strings.Join(command, " "),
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

	// Ctrl-C is for the program in the foreground. Catching the signal
	// keeps it from ending the file manager too; the program that is
	// started does not inherit the catching.
	interrupts := make(chan os.Signal, 1)
	signal.Notify(interrupts, os.Interrupt)
	defer signal.Stop(interrupts)

	err := cmd.Run()
	if exit := (*exec.ExitError)(nil); errors.As(err, &exit) {
		return nil // it ran; how it ended is its own business
	}
	return err
}

// waitEnter is System.WaitEnter for real.
func waitEnter() {
	fmt.Fprintf(os.Stdout, "\nPress Enter to go back to %s. ", Name)
	bufio.NewReader(os.Stdin).ReadString('\n')
}
