// Part of go-commander.
// SPDX-License-Identifier: GPL-3.0-or-later

package fsops

import (
	"io/fs"
	"path/filepath"
	"strings"
)

// ownSet remembers the files and directories that a job has put in place, so
// that the job can tell them from what was there before it began.
//
// Two paths can lead to one file: names that differ only in capitals on a
// file system that ignores those, or a path through a link. So what is
// remembered is the file itself, not its path. Where the system gives every
// file a number, that number is kept. Elsewhere the details of each file are
// kept under its name without capitals, and compared one by one.
type ownSet struct {
	ids    map[[2]uint64]struct{}
	byName map[string][]fs.FileInfo
}

func nameKey(path string) string { return strings.ToLower(filepath.Base(path)) }

func (o *ownSet) empty() bool { return len(o.ids) == 0 && len(o.byName) == 0 }

// add remembers the file at path, whose details are info.
func (o *ownSet) add(path string, info fs.FileInfo) {
	if id, ok := fileID(info); ok {
		if o.ids == nil {
			o.ids = make(map[[2]uint64]struct{})
		}
		o.ids[id] = struct{}{}
		return
	}
	if o.byName == nil {
		o.byName = make(map[string][]fs.FileInfo)
	}
	o.byName[nameKey(path)] = append(o.byName[nameKey(path)], info)
}

// has reports whether the file at path, whose details are info, is one that
// was remembered.
func (o *ownSet) has(fsys FS, path string, info fs.FileInfo) bool {
	if id, ok := fileID(info); ok {
		_, found := o.ids[id]
		return found
	}
	for _, mine := range o.byName[nameKey(path)] {
		if fsys.SameFile(mine, info) {
			return true
		}
	}
	return false
}
