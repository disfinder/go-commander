// Part of go-commander.
// SPDX-License-Identifier: GPL-3.0-or-later

//go:build unix

package app

import (
	"os"
	"syscall"
)

// endSignals are the signals that end the program.
var endSignals = []os.Signal{syscall.SIGHUP, syscall.SIGINT, syscall.SIGQUIT, syscall.SIGTERM}

// fromKeyboard reports whether a signal is one that a key sends: Ctrl-C or
// Ctrl-\, to every program at the terminal.
func fromKeyboard(sig os.Signal) bool {
	return sig == syscall.SIGINT || sig == syscall.SIGQUIT
}

// exitCode returns what a shell reports for a program that a signal ended.
func exitCode(sig os.Signal) int {
	if s, ok := sig.(syscall.Signal); ok {
		return 128 + int(s)
	}
	return 1
}
