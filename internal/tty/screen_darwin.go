// Part of go-commander.
// SPDX-License-Identifier: GPL-3.0-or-later

package tty

import "github.com/gdamore/tcell/v3"

// openTcell returns a tcell screen on the terminal the program runs on. On
// macOS the screen gets a terminal device of our own; see macTTY for why.
func openTcell() (tcell.Screen, error) {
	device, err := newMacTTY("/dev/tty")
	if err != nil {
		return nil, err
	}
	return tcell.NewTerminfoScreenFromTty(device)
}
