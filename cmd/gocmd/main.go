// Part of go-commander.

// Command gocmd is a two-panel file manager for the terminal.
package main

import (
	"os"

	"github.com/disfinder/go-commander/internal/app"
	"github.com/disfinder/go-commander/internal/tty"
)

func main() {
	os.Exit(app.Main(os.Args, os.Stdout, os.Stderr, tty.Open))
}
