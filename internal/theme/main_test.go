// Part of go-commander.
// SPDX-License-Identifier: GPL-3.0-or-later

package theme

import (
	"os"
	"testing"

	"github.com/disfinder/go-commander/internal/text"
)

// The pictures in these tests are of a terminal with the usual character
// widths, whatever the environment of the person who runs them says. Tests
// about East Asian widths switch them on for themselves.
func TestMain(m *testing.M) {
	text.UseEastAsianWidth(false)
	os.Exit(m.Run())
}
