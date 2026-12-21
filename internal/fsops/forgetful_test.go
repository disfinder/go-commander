// Part of go-commander.
// SPDX-License-Identifier: GPL-3.0-or-later

//go:build darwin || linux

package fsops

import (
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"syscall"
	"testing"
)

// forgetful makes a file system make up the number of a file anew every time
// it is asked for it. Linux does that for a FAT volume, the usual thing on a
// memory stick: the number lasts only for as long as the system keeps the
// file in its memory, and a long job outlasts that. Which file is which can
// still be asked at any one moment (SameFile), but a number that was noted
// down earlier says nothing.
//
// With FSOPS_FORGETFUL=1 in the environment, every job of every test of this
// package runs on such a file system.
type forgetful struct{ FS }

var madeUp atomic.Uint64

type renumbered struct {
	fs.FileInfo
	st syscall.Stat_t
}

func (r renumbered) Sys() any { return &r.st }

func renumber(info fs.FileInfo, err error) (fs.FileInfo, error) {
	if err != nil {
		return info, err
	}
	st := *info.Sys().(*syscall.Stat_t)
	st.Ino = 1<<48 + madeUp.Add(1)
	return renumbered{info, st}, nil
}

func (f forgetful) Lstat(name string) (fs.FileInfo, error) { return renumber(f.FS.Lstat(name)) }
func (f forgetful) Stat(name string) (fs.FileInfo, error)  { return renumber(f.FS.Stat(name)) }

func (f forgetful) SameFile(a, b fs.FileInfo) bool {
	real := func(info fs.FileInfo) fs.FileInfo {
		if r, ok := info.(renumbered); ok {
			return r.FileInfo
		}
		return info
	}
	return f.FS.SameFile(real(a), real(b))
}

// forgetfulOn reports whether the tests were told to run on the forgetful
// file system. The environment is looked at while a test runs, not before:
// the go command keeps the results of tests, and only so does it learn that
// a result depends on this setting.
func forgetfulOn() bool { return os.Getenv("FSOPS_FORGETFUL") != "" }

func init() {
	forgetfulMode = forgetfulOn
	quirk = func(inner FS) FS {
		if _, already := inner.(forgetful); already || !forgetfulOn() {
			return inner
		}
		return forgetful{inner}
	}
}

// The numbers of the forgetful file system are indeed of no use.
func TestForgetfulFileSystem(t *testing.T) {
	path := t.TempDir()
	fsys := forgetful{OS{}}
	a, _ := fsys.Lstat(path)
	b, _ := fsys.Lstat(path)
	idA, okA := fileID(path, a)
	idB, okB := fileID(path, b)
	if !okA || !okB || idA == idB {
		t.Errorf("two looks at one file gave the numbers %v and %v", idA, idB)
	}
	if !fsys.SameFile(a, b) {
		t.Errorf("the file system no longer knows a file from another")
	}
}

// What a job has put in place must be known again where the numbers cannot
// be relied on: by its name.
func TestOwnFilesAreKnownWithoutTheirNumbers(t *testing.T) {
	for _, op := range []Op{Copying, Moving} {
		root := t.TempDir()
		dst := mkdirAll(t, filepath.Join(root, "dst"))
		write(t, filepath.Join(root, "a", "notes"), "from a")
		write(t, filepath.Join(root, "b", "notes"), "from b")
		write(t, filepath.Join(root, "a", "d", "same"), "from a")
		write(t, filepath.Join(root, "b", "d", "same"), "from b")
		write(t, filepath.Join(root, "a", "other"), "new")
		write(t, filepath.Join(dst, "other"), "old")
		// Where capitals count, a neighbour with another spelling changes
		// nothing: the name the job wrote is still the job's.
		want := []string{"d/", "d/same=from a", "notes=from a", "other=new"}
		if !caseBlind(t, root) {
			write(t, filepath.Join(dst, "Notes"), "a neighbour")
			write(t, filepath.Join(dst, "D", "same"), "a neighbour")
			want = []string{"D/", "D/same=a neighbour", "Notes=a neighbour", "d/", "d/same=from a", "notes=from a", "other=new"}
		}

		// "Replace all" is said about a file that was there before.
		h := &fake{t: t, answers: []Answer{OverwriteAll}, recovery: []Recovery{SkipThis, SkipThis}}
		j := &Job{Handler: h, FS: forgetful{OS{}}}
		sources := []string{
			filepath.Join(root, "a", "other"),
			filepath.Join(root, "a", "notes"), filepath.Join(root, "a", "d"),
			filepath.Join(root, "b", "notes"), filepath.Join(root, "b", "d"),
		}
		var err error
		if op == Moving {
			err = j.Move(sources, dst)
		} else {
			err = j.Copy(sources, dst)
		}
		if err != nil {
			t.Fatalf("%v: %v", op, err)
		}
		h.done()
		if len(h.failures) != 2 {
			t.Fatalf("%v: %d failures, want 2: %v", op, len(h.failures), h.failures)
		}
		wantFailure(t, h.failures[0], op.String(), filepath.Join(root, "b", "notes"), ErrCollision)
		wantFailure(t, h.failures[1], op.String(), filepath.Join(root, "b", "d", "same"), ErrCollision)
		wantTree(t, dst, want...)
		wantTree(t, filepath.Join(root, "b"), "d/", "d/same=from b", "notes=from b")
	}
}

// And by a name that differs in capitals, where that is the same name.
func TestOwnFilesAreKnownWithoutTheirNumbersUnderAnotherSpelling(t *testing.T) {
	root := t.TempDir()
	if !caseBlind(t, root) {
		t.Skip("this file system tells capitals from small letters")
	}
	dst := mkdirAll(t, filepath.Join(root, "dst"))
	write(t, filepath.Join(root, "a", "Makefile"), "from a")
	write(t, filepath.Join(root, "b", "makefile"), "from b")
	write(t, filepath.Join(root, "a", "Docs", "notes"), "from a")
	write(t, filepath.Join(root, "b", "docs", "notes"), "from b")

	h := &fake{t: t, recovery: []Recovery{SkipThis, SkipThis}}
	j := &Job{Handler: h, FS: forgetful{OS{}}}
	sources := []string{
		filepath.Join(root, "a", "Makefile"), filepath.Join(root, "a", "Docs"),
		filepath.Join(root, "b", "makefile"), filepath.Join(root, "b", "docs"),
	}
	if err := j.Move(sources, dst); err != nil {
		t.Fatal(err)
	}
	h.done()
	if len(h.failures) != 2 {
		t.Fatalf("%d failures, want 2: %v", len(h.failures), h.failures)
	}
	wantFailure(t, h.failures[0], "move", filepath.Join(root, "b", "makefile"), ErrCollision)
	wantFailure(t, h.failures[1], "move", filepath.Join(root, "b", "docs", "notes"), ErrCollision)
	if read(t, filepath.Join(dst, "Makefile")) != "from a" || read(t, filepath.Join(dst, "Docs", "notes")) != "from a" {
		t.Errorf("what the job brought first was replaced")
	}
	wantTree(t, filepath.Join(root, "b"), "docs/", "docs/notes=from b", "makefile=from b")
}

func TestFoldKey(t *testing.T) {
	same := [][]string{
		{"Makefile", "makefile", "MAKEFILE"},
		{"\u039f\u0394\u039f\u03a3", "\u03bf\u03b4\u03bf\u03c3", "\u03bf\u03b4\u03bf\u03c2"}, // the two small sigmas
		{"\u212a", "k", "K"}, // the Kelvin sign
		{"stra\u00dfe"},
	}
	keys := map[string]int{}
	for i, group := range same {
		for _, name := range group {
			if foldKey(name) != foldKey(group[0]) {
				t.Errorf("%q and %q have different keys", name, group[0])
			}
			for _, other := range group {
				if !strings.EqualFold(name, other) {
					t.Errorf("the test is wrong: %q and %q are not equal but for case", name, other)
				}
			}
		}
		if before, taken := keys[foldKey(group[0])]; taken {
			t.Errorf("groups %d and %d share a key", before, i)
		}
		keys[foldKey(group[0])] = i
	}
	if foldKey("strasse") == foldKey("stra\u00dfe") {
		t.Errorf("a sharp s and a double s are not the same letter in a file name")
	}
}
