// Part of go-commander.
// SPDX-License-Identifier: GPL-3.0-or-later

// This is the negation of the constraint in backend_tcell.go: the targets on
// which tcell has no terminal screen (wasip1 today).

//go:build !((!js && !wasm) || (js && wasm))

package tty

// Open reports that this target has no terminal backend.
func Open() (Screen, error) {
	return nil, ErrNoTerminal
}
