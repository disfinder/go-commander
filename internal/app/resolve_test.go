// Part of go-commander.
// SPDX-License-Identifier: GPL-3.0-or-later

package app

import (
	"path/filepath"
	"testing"

	"github.com/disfinder/go-commander/internal/panel"
)

func TestResolve(t *testing.T) {
	sep := string(filepath.Separator)
	root := filepath.VolumeName(t.TempDir()) + sep
	p := &panel.Panel{Dir: filepath.Join(root, "home", "me", "docs"), Home: filepath.Join(root, "home", "me")}
	tests := []struct {
		typed, want string
	}{
		{"name", filepath.Join(p.Dir, "name")},
		{"sub" + sep + "name", filepath.Join(p.Dir, "sub", "name")},
		{"sub" + sep, filepath.Join(p.Dir, "sub") + sep},
		{".." + sep + "other", filepath.Join(p.Home, "other")},
		{".", p.Dir},
		{"~", p.Home},
		{"~" + sep, p.Home + sep},
		{"~" + sep + "x", filepath.Join(p.Home, "x")},
		{"~x", filepath.Join(p.Dir, "~x")}, // a name that starts with a tilde
		{filepath.Join(root, "tmp", "x"), filepath.Join(root, "tmp", "x")},
		{filepath.Join(root, "tmp") + sep, filepath.Join(root, "tmp") + sep},
		{filepath.Join(root, "tmp", "..", "x"), filepath.Join(root, "x")},
		{root, root},
	}
	for _, tt := range tests {
		got, err := resolve(tt.typed, p)
		if err != nil || got != tt.want {
			t.Errorf("resolve(%q) = %q, %v; want %q", tt.typed, got, err, tt.want)
		}
	}

	// Without a home directory the tilde is a name like any other.
	homeless := &panel.Panel{Dir: p.Dir}
	if got, _ := resolve("~"+sep+"x", homeless); got != filepath.Join(p.Dir, "~", "x") {
		t.Errorf("without a home directory: %q", got)
	}
}
