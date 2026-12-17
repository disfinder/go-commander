// Part of go-commander.

package text

import (
	"os"
	"testing"
)

// The expected values in these tests are for a terminal with the usual
// character widths, whatever the environment of the person who runs them
// says. Tests about East Asian widths switch them on for themselves.
func TestMain(m *testing.M) {
	UseEastAsianWidth(false)
	os.Exit(m.Run())
}
