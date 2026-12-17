// Part of go-commander.
// SPDX-License-Identifier: GPL-3.0-or-later

//go:build !darwin && ((!js && !wasm) || (js && wasm))

package tty

import "github.com/gdamore/tcell/v3"

// openTcell returns a tcell screen on the terminal the program runs on.
func openTcell() (tcell.Screen, error) { return tcell.NewScreen() }
