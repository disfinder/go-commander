// Part of go-commander.
// SPDX-License-Identifier: GPL-3.0-or-later

//go:build !(unix || (js && wasm) || wasip1 || windows)

package fsops

import "io/fs"

// fileID returns the pair of numbers by which the system tells one file from
// all others. Here the details of a file do not hold such numbers in a form
// that can be read, so ok is always false and files are compared one by one.
func fileID(string, fs.FileInfo) (id [2]uint64, ok bool) { return id, false }
