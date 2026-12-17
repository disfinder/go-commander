// Part of go-commander.
// SPDX-License-Identifier: GPL-3.0-or-later

//go:build !windows

package panel

import "io/fs"

// hiddenAttribute reports whether a file has a "hidden" attribute. Only
// Windows has one; elsewhere a leading dot is all there is.
func hiddenAttribute(fs.FileInfo) bool { return false }
