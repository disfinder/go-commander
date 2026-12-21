// Part of go-commander.
// SPDX-License-Identifier: GPL-3.0-or-later

package fsops

import (
	"hash/maphash"
	"io/fs"
	"path/filepath"
	"strings"
	"unicode"
)

// ownSet remembers the files and directories that a job has put in place, so
// that the job can tell them from what was there before it began. It must
// never take one of its own for a stranger: a stranger may be replaced when
// the user says so, and by then one of its own can be the only copy of what
// the user is moving.
//
// Two paths can lead to one file: names that differ only in capitals on a
// file system that ignores those, or a path through a link. So a file is
// remembered in two ways, and it is known again if either says so.
//
// By its number. Where the system gives every file a number, that is the
// file itself, whatever it is called. But not every number can be relied on.
// For a FAT volume Linux makes the numbers up, and makes up new ones once it
// has dropped a file from its memory, which a long job outlasts. Where the
// details of a file hold no number at all, the details are kept under the
// name without capitals and compared one by one.
//
// By its name. The job knows every path it has written. The same path again
// is the same place. And a name that differs from one of those in capitals
// only is the same place too, if the directory lists one name of that kind
// and not two: see named.
type ownSet struct {
	ids    map[[2]uint64]struct{}
	byName map[string][]fs.FileInfo

	// The paths, as hashes: a job can put a million files in place.
	seed   maphash.Seed
	paths  map[uint64]struct{} // every path as it was written
	folded map[uint64]struct{} // every path, its last element as foldKey has it
}

func nameKey(path string) string { return strings.ToLower(filepath.Base(path)) }

// foldKey returns a name with every letter replaced by the least of the
// letters that differ from it only in case. Two names have the same key
// exactly if they are equal but for case, as strings.EqualFold sees it.
func foldKey(name string) string {
	return strings.Map(func(r rune) rune {
		least := r
		for f := unicode.SimpleFold(r); f != r; f = unicode.SimpleFold(f) {
			least = min(least, f)
		}
		return least
	}, name)
}

func (o *ownSet) empty() bool { return len(o.paths) == 0 }

func (o *ownSet) hashPath(path string) uint64 { return maphash.String(o.seed, path) }

// hashFolded hashes a path with its last element in the form of foldKey. The
// directory is taken as it is written: a job writes the path of one
// directory in one way.
func (o *ownSet) hashFolded(path string) uint64 {
	return maphash.String(o.seed, filepath.Dir(path)+"\x00"+foldKey(filepath.Base(path)))
}

// add remembers the file at path, whose details are info.
func (o *ownSet) add(path string, info fs.FileInfo) {
	if o.paths == nil {
		o.seed = maphash.MakeSeed()
		o.paths = make(map[uint64]struct{})
		o.folded = make(map[uint64]struct{})
	}
	path = filepath.Clean(path)
	o.paths[o.hashPath(path)] = struct{}{}
	o.folded[o.hashFolded(path)] = struct{}{}

	if id, ok := fileID(path, info); ok {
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
	if o.empty() {
		return false
	}
	if id, ok := fileID(path, info); ok {
		if _, found := o.ids[id]; found {
			return true
		}
	}
	for _, mine := range o.byName[nameKey(path)] {
		if fsys.SameFile(mine, info) {
			return true
		}
	}
	return o.named(fsys, path)
}

// named reports whether path, at which there is a file, is a place the job
// has written to: under this very name, or under one that differs from it in
// capitals only and is the same file to the file system.
//
// Whether it is the same file, the directory says. A file system that tells
// "Makefile" from "makefile" lists both when both are there. One that does
// not has a single file for the two, under whichever spelling it kept.
func (o *ownSet) named(fsys FS, path string) bool {
	path = filepath.Clean(path)
	if _, written := o.paths[o.hashPath(path)]; written {
		return true
	}
	if _, alike := o.folded[o.hashFolded(path)]; !alike {
		return false
	}
	entries, err := fsys.ReadDir(filepath.Dir(path))
	if err != nil {
		// It cannot be told. To take the file for one of the job's own
		// costs a refusal; to take it for a stranger can cost the file.
		return true
	}
	key, alike := foldKey(filepath.Base(path)), 0
	for _, e := range entries {
		if foldKey(e.Name()) == key {
			alike++
		}
	}
	return alike == 1
}
