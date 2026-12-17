// Part of go-commander.
// SPDX-License-Identifier: GPL-3.0-or-later

package panel

import (
	"io/fs"
	"syscall"
)

// hiddenAttribute reports whether a file has the "hidden" attribute.
func hiddenAttribute(info fs.FileInfo) bool {
	if info == nil {
		return false
	}
	data, ok := info.Sys().(*syscall.Win32FileAttributeData)
	return ok && data.FileAttributes&syscall.FILE_ATTRIBUTE_HIDDEN != 0
}
