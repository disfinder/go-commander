// Part of go-commander.
// SPDX-License-Identifier: GPL-3.0-or-later

package app

import (
	"testing"

	"github.com/disfinder/go-commander/internal/panel"
)

// On Windows a path can start at the root of the drive one is on, or name a
// drive without saying where on it. This test has never run: no Windows
// machine was at hand when it was written.
func TestResolveOnWindows(t *testing.T) {
	p := &panel.Panel{Dir: `C:\Users\me\docs`, Home: `C:\Users\me`}
	tests := []struct {
		typed, want string
	}{
		{`\backup\`, `C:\backup\`},
		{`\backup\file.txt`, `C:\backup\file.txt`},
		{`/backup/file.txt`, `C:\backup\file.txt`},
		{`D:\x\y`, `D:\x\y`},
		{`D:\`, `D:\`},
		{`name`, `C:\Users\me\docs\name`},
		{`~\x`, `C:\Users\me\x`},
	}
	for _, tt := range tests {
		got, err := resolve(tt.typed, p)
		if err != nil || got != tt.want {
			t.Errorf("resolve(%q) = %q, %v; want %q", tt.typed, got, err, tt.want)
		}
	}
	// "D:name" is a name in the directory one is in on drive D, which is
	// something this program does not keep track of.
	if got, err := resolve(`D:name`, p); err == nil {
		t.Errorf("resolve(D:name) = %q, want an error", got)
	}

	share := &panel.Panel{Dir: `\\server\share\dir`}
	if got, err := resolve(`\other`, share); err != nil || got != `\\server\share\other` {
		t.Errorf("on a share: resolve = %q, %v", got, err)
	}
}
