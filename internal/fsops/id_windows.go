// Part of go-commander.
// SPDX-License-Identifier: GPL-3.0-or-later

package fsops

import (
	"io/fs"

	"golang.org/x/sys/windows"
)

// fileID returns the pair of numbers by which the system tells one file from
// all others: the serial number of the volume it is on and its index there.
// On Windows the details of a file do not hold them, so the file is opened
// to ask: the file itself, not what a link leads to. ok is false if that
// fails.
//
// Names are no substitute here. One file can have two names that have no
// letter in common: a long one and a short one, such as LongFileName.txt and
// LONGFI~1.TXT.
func fileID(path string, _ fs.FileInfo) (id [2]uint64, ok bool) {
	name, err := windows.UTF16PtrFromString(path)
	if err != nil {
		return id, false
	}
	const (
		share = windows.FILE_SHARE_READ | windows.FILE_SHARE_WRITE | windows.FILE_SHARE_DELETE
		flags = windows.FILE_FLAG_BACKUP_SEMANTICS | windows.FILE_FLAG_OPEN_REPARSE_POINT
	)
	h, err := windows.CreateFile(name, 0, share, nil, windows.OPEN_EXISTING, flags, 0)
	if err != nil {
		return id, false
	}
	defer windows.CloseHandle(h)
	var d windows.ByHandleFileInformation
	if err := windows.GetFileInformationByHandle(h, &d); err != nil {
		return id, false
	}
	return [2]uint64{uint64(d.VolumeSerialNumber), uint64(d.FileIndexHigh)<<32 | uint64(d.FileIndexLow)}, true
}
