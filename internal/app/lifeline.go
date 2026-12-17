// Part of go-commander.
// SPDX-License-Identifier: GPL-3.0-or-later

package app

import (
	"os"
	"os/signal"
	"sync/atomic"

	"github.com/disfinder/go-commander/internal/tty"
)

// lifeline gives the terminal back when the program is told from outside to
// end: when it is killed, or when its terminal window is closed. Without it
// the shell would be left with a terminal that shows nothing that is typed,
// on a screen that is not its own.
type lifeline struct {
	signals chan os.Signal
	done    chan struct{}
	// lent is set while another program has the terminal. Ctrl-C and
	// Ctrl-\ typed there are meant for that program. The system sends
	// them to us as well, and we stay.
	lent atomic.Bool
}

// watchSignals starts to watch for the signals that end the program. When
// one comes, the screen is given back and exit is called with the exit code
// that a shell expects after that signal.
func watchSignals(scr tty.Screen, exit func(code int)) *lifeline {
	l := &lifeline{signals: make(chan os.Signal, 4), done: make(chan struct{})}
	signal.Notify(l.signals, endSignals...)
	go func() {
		for {
			select {
			case <-l.done:
				return
			case sig := <-l.signals:
				if l.lent.Load() && fromKeyboard(sig) {
					continue
				}
				scr.Fini()
				exit(exitCode(sig))
				return
			}
		}
	}()
	return l
}

// stop ends the watching.
func (l *lifeline) stop() {
	signal.Stop(l.signals)
	close(l.done)
}
