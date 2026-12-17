// Part of go-commander.
// SPDX-License-Identifier: GPL-3.0-or-later

//go:build unix || (js && wasm) || wasip1

package fsops

import (
	"io/fs"
	"syscall"
)

// fileID returns the pair of numbers by which the system tells one file from
// all others: the device it is on and its number there. ok is false if the
// details of the file do not hold them.
func fileID(info fs.FileInfo) (id [2]uint64, ok bool) {
	st, ok := info.Sys().(*syscall.Stat_t)
	if !ok {
		return id, false
	}
	return [2]uint64{uint64(st.Dev), uint64(st.Ino)}, true
}
