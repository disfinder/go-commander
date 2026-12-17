// Part of go-commander.
// SPDX-License-Identifier: GPL-3.0-or-later

// Command gocmd is a two-panel file manager for the terminal.
package main

import (
	"os"

	"github.com/disfinder/go-commander/internal/app"
	"github.com/disfinder/go-commander/internal/tty"
)

func main() {
	os.Exit(app.Main(os.Args, app.System{Stdout: os.Stdout, Stderr: os.Stderr, Open: tty.Open}))
}
