// Part of go-commander.

//go:build !darwin && ((!js && !wasm) || (js && wasm))

package tty

import "github.com/gdamore/tcell/v3"

// openTcell returns a tcell screen on the terminal the program runs on.
func openTcell() (tcell.Screen, error) { return tcell.NewScreen() }
