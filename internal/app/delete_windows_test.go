// Part of go-commander.
// SPDX-License-Identifier: GPL-3.0-or-later

package app

import (
	"os"
	"slices"
	"testing"

	"github.com/disfinder/go-commander/internal/tty"
)

// Windows lists a file whose name ends in a dot, but asked for that name it
// looks for the name without the dot. Such a file has not "changed since the
// list was read", however often one looks: the user is asked as usual and
// then told what is the matter with the name.
func TestDeleteANameThatWindowsCannotReach(t *testing.T) {
	w := newWorld(t, 120, 14)
	// The prefix makes Windows take the name as it is written. Without it
	// the file could not be removed again either, and the directory of the
	// test would stay behind.
	odd := `\\?\` + w.path("left/report.")
	if err := os.WriteFile(odd, []byte("odd"), 0o644); err != nil {
		t.Skipf("cannot make a file whose name ends in a dot: %v", err)
	}
	t.Cleanup(func() { os.Remove(odd) })
	names := func() []string {
		entries, err := os.ReadDir(w.left)
		if err != nil {
			t.Fatal(err)
		}
		var out []string
		for _, e := range entries {
			out = append(out, e.Name())
		}
		return out
	}
	if !slices.Contains(names(), "report.") {
		t.Skipf("the directory does not list the name with its dot: %q", names())
	}

	w.scr.Script().
		Key(kEnd, tty.F(8)).Snap("ask").Key(kEnter).Snap("why").Text("t").
		Key(kQuit)
	w.start()

	contains(t, w.snap("ask"), `Delete "report."?`)
	contains(t, w.snap("why"), "Cannot delete", "report.", "ends in a dot or a blank")
	if !slices.Contains(names(), "report.") {
		t.Errorf("the file is gone: %q", names())
	}
}
