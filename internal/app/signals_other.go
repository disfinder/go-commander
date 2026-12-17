// Part of go-commander.
// SPDX-License-Identifier: GPL-3.0-or-later

//go:build !unix

package app

import "os"

// endSignals are the signals that end the program.
var endSignals = []os.Signal{os.Interrupt}

// fromKeyboard reports whether a signal is one that a key sends.
func fromKeyboard(sig os.Signal) bool { return sig == os.Interrupt }

// exitCode returns the exit code for a program that a signal ended.
func exitCode(os.Signal) int { return 1 }
