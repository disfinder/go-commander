// Part of go-commander.
// SPDX-License-Identifier: GPL-3.0-or-later

package fsops

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

func TestMoveFile(t *testing.T) {
	root := t.TempDir()
	src, dst := filepath.Join(root, "src", "a.txt"), filepath.Join(root, "dst")
	writeMode(t, src, "hello", 0o640)
	mkdir(t, dst)

	h := quiet(t)
	j := &Job{Handler: h}
	if err := j.Move([]string{src}, dst); err != nil {
		t.Fatal(err)
	}
	wantTree(t, root, "dst/", "dst/a.txt=hello", "src/")
	if j.Files != 1 || !reflect.DeepEqual(j.Done, []string{src}) {
		t.Errorf("Files = %d, Done = %v", j.Files, j.Done)
	}
	if want := []string{"move " + src + " -> " + filepath.Join(dst, "a.txt")}; !reflect.DeepEqual(h.work, want) {
		t.Errorf("reported work %v, want %v", h.work, want)
	}
}

func TestMoveRenamesInPlace(t *testing.T) {
	root := t.TempDir()
	write(t, filepath.Join(root, "old.txt"), "x")
	write(t, filepath.Join(root, "dir", "f"), "f")

	j := &Job{Handler: quiet(t)}
	if err := j.Move([]string{filepath.Join(root, "old.txt")}, filepath.Join(root, "new.txt")); err != nil {
		t.Fatal(err)
	}
	if err := j.Move([]string{filepath.Join(root, "dir")}, filepath.Join(root, "renamed")); err != nil {
		t.Fatal(err)
	}
	wantTree(t, root, "new.txt=x", "renamed/", "renamed/f=f")
	if j.Files != 1 || j.Dirs != 1 {
		t.Errorf("counted %d files and %d directories, want 1 and 1", j.Files, j.Dirs)
	}
}

func TestMoveTree(t *testing.T) {
	root := t.TempDir()
	top := project(t, root)
	dst := mkdirAll(t, filepath.Join(root, "dst"))

	j := &Job{Handler: quiet(t)}
	if err := j.Move([]string{top}, dst); err != nil {
		t.Fatal(err)
	}
	wantTree(t, dst, projectTree...)
	wantTree(t, filepath.Dir(top))
	if !reflect.DeepEqual(j.Done, []string{top}) {
		t.Errorf("Done = %v", j.Done)
	}
}

func TestMoveConflicts(t *testing.T) {
	tests := []struct {
		name    string
		answers []Answer
		wantSrc []string
		wantDst []string
	}{
		{"overwrite", []Answer{Overwrite, Overwrite, Overwrite},
			nil,
			[]string{"a.txt=new a.txt", "b.txt=new b.txt", "c.txt=new c.txt"}},
		{"skip leaves both files where they are", []Answer{Skip, Overwrite, Skip},
			[]string{"a.txt=new a.txt", "c.txt=new c.txt"},
			[]string{"a.txt=old a.txt", "b.txt=new b.txt", "c.txt=old c.txt"}},
		{"overwrite all", []Answer{OverwriteAll},
			nil,
			[]string{"a.txt=new a.txt", "b.txt=new b.txt", "c.txt=new c.txt"}},
		{"skip all", []Answer{SkipAll},
			[]string{"a.txt=new a.txt", "b.txt=new b.txt", "c.txt=new c.txt"},
			[]string{"a.txt=old a.txt", "b.txt=old b.txt", "c.txt=old c.txt"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			root, sources, dst := conflictSetup(t)
			h := &fake{t: t, answers: tt.answers}
			if err := (&Job{Handler: h}).Move(sources, dst); err != nil {
				t.Fatal(err)
			}
			h.done()
			wantTree(t, filepath.Join(root, "src"), tt.wantSrc...)
			wantTree(t, dst, tt.wantDst...)
			noLeftovers(t, root)
		})
	}
}

func TestMoveToAnotherDisk(t *testing.T) {
	root := t.TempDir()
	disk := mkdirAll(t, filepath.Join(root, "disk"))
	src := filepath.Join(root, "src", "a.txt")
	writeMode(t, src, "hello", 0o640)

	j := &Job{Handler: quiet(t), FS: faultFS{rename: twoDisks(disk)}}
	if err := j.Move([]string{src}, disk); err != nil {
		t.Fatal(err)
	}
	wantTree(t, root, "disk/", "disk/a.txt=hello", "src/")
	info, err := os.Stat(filepath.Join(disk, "a.txt"))
	if err != nil {
		t.Fatal(err)
	}
	if !info.ModTime().Equal(stamp) {
		t.Errorf("the moved file is dated %v, want %v", info.ModTime(), stamp)
	}
	if keepsModes() && info.Mode().Perm() != 0o640 {
		t.Errorf("the moved file has permissions %v", info.Mode().Perm())
	}
	if j.Files != 1 || j.Bytes != 5 || !reflect.DeepEqual(j.Done, []string{src}) {
		t.Errorf("Files = %d, Bytes = %d, Done = %v", j.Files, j.Bytes, j.Done)
	}
	noLeftovers(t, root)
}

func TestMoveTreeToAnotherDisk(t *testing.T) {
	root := t.TempDir()
	disk := mkdirAll(t, filepath.Join(root, "disk"))
	top := project(t, root)
	symlink(t, "README", filepath.Join(top, "link"))
	os.Chtimes(top, stamp, stamp)

	j := &Job{Handler: quiet(t), FS: faultFS{rename: twoDisks(disk)}}
	if err := j.Move([]string{top}, disk); err != nil {
		t.Fatal(err)
	}
	wantTree(t, disk,
		"proj/", "proj/README=r", "proj/code/", "proj/code/main.go=m",
		"proj/code/util/", "proj/code/util/u.go=u", "proj/empty/", "proj/link -> README")
	wantTree(t, filepath.Dir(top))
	if info, _ := os.Stat(filepath.Join(disk, "proj", "code")); !info.ModTime().Equal(stamp) {
		t.Errorf("proj/code is dated %v, want %v", info.ModTime(), stamp)
	}
	if !reflect.DeepEqual(j.Done, []string{top}) {
		t.Errorf("Done = %v", j.Done)
	}
	noLeftovers(t, root)
}

// What could not be moved must stay where it was, with the directories that
// hold it.
func TestMoveTreeToAnotherDiskWithASkippedFile(t *testing.T) {
	root := t.TempDir()
	disk := mkdirAll(t, filepath.Join(root, "disk"))
	top := project(t, root)
	write(t, filepath.Join(disk, "proj", "code", "main.go"), "old")

	h := &fake{t: t, answers: []Answer{Skip}}
	j := &Job{Handler: h, FS: faultFS{rename: twoDisks(disk)}}
	if err := j.Move([]string{top}, disk); err != nil {
		t.Fatal(err)
	}
	h.done()
	wantTree(t, disk,
		"proj/", "proj/README=r", "proj/code/", "proj/code/main.go=old",
		"proj/code/util/", "proj/code/util/u.go=u", "proj/empty/")
	wantTree(t, filepath.Dir(top), "proj/", "proj/code/", "proj/code/main.go=m")
	if len(j.Done) != 0 {
		t.Errorf("Done = %v, want nothing: a file stayed behind", j.Done)
	}
}

func TestMoveDoesNotCopyWhenRenamingIsForbidden(t *testing.T) {
	root := t.TempDir()
	src, dst := filepath.Join(root, "src", "a.txt"), mkdirAll(t, filepath.Join(root, "dst"))
	write(t, src, "A")

	// Only the move itself is forbidden. A copy would get through, and that
	// is what must not be tried: it would leave the user with two files.
	forbidden := func(oldname, newname string) error {
		if filepath.Dir(oldname) != filepath.Dir(newname) {
			return &os.LinkError{Op: "rename", Old: oldname, New: newname, Err: fs.ErrPermission}
		}
		return os.Rename(oldname, newname)
	}
	h := &fake{t: t, recovery: []Recovery{SkipThis}}
	j := &Job{Handler: h, FS: faultFS{rename: forbidden}}
	if err := j.Move([]string{src}, dst); err != nil {
		t.Fatal(err)
	}
	h.done()
	wantFailure(t, h.failures[0], "move", src, fs.ErrPermission)
	wantTree(t, root, "dst/", "src/", "src/a.txt=A")
}

func TestMoveDoesNotCopyATreeWhenRenamingIsForbidden(t *testing.T) {
	root := t.TempDir()
	top := project(t, root)
	dst := mkdirAll(t, filepath.Join(root, "dst"))

	forbidden := func(oldname, newname string) error {
		if filepath.Dir(oldname) != filepath.Dir(newname) {
			return &os.LinkError{Op: "rename", Old: oldname, New: newname, Err: fs.ErrPermission}
		}
		return os.Rename(oldname, newname)
	}
	h := &fake{t: t, recovery: []Recovery{SkipThis}}
	j := &Job{Handler: h, FS: faultFS{rename: forbidden}}
	if err := j.Move([]string{top}, dst); err != nil {
		t.Fatal(err)
	}
	h.done()
	wantFailure(t, h.failures[0], "move", top, fs.ErrPermission)
	wantTree(t, dst)
	wantTree(t, filepath.Dir(top), projectTree...)
}

func TestMoveToAnotherDiskWhenTheSourceCannotBeDeleted(t *testing.T) {
	root := t.TempDir()
	disk := mkdirAll(t, filepath.Join(root, "disk"))
	src := filepath.Join(root, "src", "a.txt")
	write(t, src, "A")

	fsys := faultFS{rename: twoDisks(disk), remove: func(name string) error {
		if name == src {
			return &fs.PathError{Op: "remove", Path: name, Err: fs.ErrPermission}
		}
		return os.Remove(name)
	}}
	h := &fake{t: t, recovery: []Recovery{SkipThis}}
	j := &Job{Handler: h, FS: fsys}
	if err := j.Move([]string{src}, disk); err != nil {
		t.Fatal(err)
	}
	h.done()
	wantFailure(t, h.failures[0], "delete", src, fs.ErrPermission)
	wantTree(t, root, "disk/", "disk/a.txt=A", "src/", "src/a.txt=A")
	if len(j.Done) != 0 {
		t.Errorf("Done = %v, want nothing: the source is still there", j.Done)
	}
}

func TestMoveMergesDirectories(t *testing.T) {
	root := t.TempDir()
	top := project(t, root)
	dst := filepath.Join(root, "dst")
	write(t, filepath.Join(dst, "proj", "keep.txt"), "k")
	write(t, filepath.Join(dst, "proj", "README"), "old")

	h := &fake{t: t, answers: []Answer{Overwrite}}
	j := &Job{Handler: h}
	if err := j.Move([]string{top}, dst); err != nil {
		t.Fatal(err)
	}
	h.done()
	wantTree(t, dst,
		"proj/", "proj/README=r", "proj/code/", "proj/code/main.go=m",
		"proj/code/util/", "proj/code/util/u.go=u", "proj/empty/", "proj/keep.txt=k")
	wantTree(t, filepath.Dir(top))
	if !reflect.DeepEqual(j.Done, []string{top}) {
		t.Errorf("Done = %v", j.Done)
	}
}

// Some systems refuse to rename a directory onto one that exists, and call
// that a lack of permission. Merging must not depend on trying.
func TestMoveMergesDirectoriesWithoutRenamingOntoOne(t *testing.T) {
	root := t.TempDir()
	top := project(t, root)
	dst := filepath.Join(root, "dst")
	write(t, filepath.Join(dst, "proj", "keep.txt"), "k")

	strict := func(oldname, newname string) error {
		if info, err := os.Lstat(newname); err == nil && info.IsDir() {
			return &os.LinkError{Op: "rename", Old: oldname, New: newname, Err: fs.ErrPermission}
		}
		return os.Rename(oldname, newname)
	}
	j := &Job{Handler: quiet(t), FS: faultFS{rename: strict}}
	if err := j.Move([]string{top}, dst); err != nil {
		t.Fatal(err)
	}
	wantTree(t, dst,
		"proj/", "proj/README=r", "proj/code/", "proj/code/main.go=m",
		"proj/code/util/", "proj/code/util/u.go=u", "proj/empty/", "proj/keep.txt=k")
	wantTree(t, filepath.Dir(top))
}

func TestMoveDirectoryIntoItself(t *testing.T) {
	for _, into := range []string{"", "code", filepath.Join("code", "new")} {
		root := t.TempDir()
		top := project(t, root)
		h := &fake{t: t, recovery: []Recovery{SkipThis}}
		j := &Job{Handler: h}
		if err := j.Move([]string{top}, filepath.Join(top, into)+string(filepath.Separator)); err != nil {
			t.Fatalf("into %q: %v", into, err)
		}
		h.done()
		if len(h.failures) != 1 {
			t.Fatalf("into %q: %d failures, want 1", into, len(h.failures))
		}
		wantFailure(t, h.failures[0], "move", top, ErrIntoItself)
		wantTree(t, filepath.Dir(top), projectTree...)
	}
}

func TestMoveOntoItself(t *testing.T) {
	root := t.TempDir()
	a := filepath.Join(root, "a.txt")
	write(t, a, "precious")
	write(t, filepath.Join(root, "d", "f"), "f")

	for _, tt := range []struct{ src, dest string }{
		{a, root}, {a, a}, {filepath.Join(root, "d"), root},
	} {
		h := &fake{t: t, recovery: []Recovery{SkipThis}}
		if err := (&Job{Handler: h}).Move([]string{tt.src}, tt.dest); err != nil {
			t.Fatal(err)
		}
		h.done()
		if len(h.failures) != 1 {
			t.Fatalf("%s to %s: %d failures, want 1", tt.src, tt.dest, len(h.failures))
		}
		wantFailure(t, h.failures[0], "move", tt.src, ErrSameFile)
		wantTree(t, root, "a.txt=precious", "d/", "d/f=f")
	}
}

// caseBlind reports whether names that differ only in case are the same file
// in dir.
func caseBlind(t *testing.T, dir string) bool {
	t.Helper()
	write(t, filepath.Join(dir, "probe"), "")
	defer os.Remove(filepath.Join(dir, "probe"))
	_, err := os.Stat(filepath.Join(dir, "PROBE"))
	return err == nil
}

func names(t *testing.T, dir string) []string {
	t.Helper()
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	var out []string
	for _, e := range entries {
		out = append(out, e.Name())
	}
	return out
}

func TestMoveChangesTheCaseOfAName(t *testing.T) {
	root := t.TempDir()
	if !caseBlind(t, root) {
		t.Skip("this file system tells capitals from small letters")
	}
	write(t, filepath.Join(root, "readme.txt"), "r")
	write(t, filepath.Join(root, "docs", "f"), "f")

	j := &Job{Handler: quiet(t)}
	if err := j.Move([]string{filepath.Join(root, "readme.txt")}, filepath.Join(root, "README.txt")); err != nil {
		t.Fatal(err)
	}
	if err := j.Move([]string{filepath.Join(root, "docs")}, filepath.Join(root, "Docs")); err != nil {
		t.Fatal(err)
	}
	if got := names(t, root); !reflect.DeepEqual(got, []string{"Docs", "README.txt"}) {
		t.Errorf("names = %v", got)
	}
	wantTree(t, root, "Docs/", "Docs/f=f", "README.txt=r")
}

// lazyRename is a Rename that does nothing, and says it is done, when a file
// is to get another spelling of the name it has. Linux behaves so on a FAT
// volume: to the system the two names are one file, and renaming a file to
// itself is no work.
func lazyRename(oldname, newname string) error {
	if filepath.Dir(oldname) == filepath.Dir(newname) && strings.EqualFold(filepath.Base(oldname), filepath.Base(newname)) {
		return nil
	}
	return os.Rename(oldname, newname)
}

// The job must not take the system's word for it: the user asked for the
// new spelling and is told that it is done.
func TestMoveChangesTheCaseOfANameWhereRenamingDoesNothing(t *testing.T) {
	root := t.TempDir()
	if !caseBlind(t, root) {
		t.Skip("this file system tells capitals from small letters")
	}
	write(t, filepath.Join(root, "readme.txt"), "r")
	write(t, filepath.Join(root, "docs", "f"), "f")

	j := &Job{Handler: quiet(t), FS: faultFS{rename: lazyRename}}
	if err := j.Move([]string{filepath.Join(root, "readme.txt")}, filepath.Join(root, "README.txt")); err != nil {
		t.Fatal(err)
	}
	if err := j.Move([]string{filepath.Join(root, "docs")}, filepath.Join(root, "Docs")); err != nil {
		t.Fatal(err)
	}
	if got := names(t, root); !reflect.DeepEqual(got, []string{"Docs", "README.txt"}) {
		t.Errorf("names = %v", got)
	}
	wantTree(t, root, "Docs/", "Docs/f=f", "README.txt=r")
	if j.Files != 1 || j.Dirs != 1 {
		t.Errorf("counted %d files and %d directories, want 1 and 1", j.Files, j.Dirs)
	}
}

// The other way leads over a third name. If the file gets stuck there, it is
// put back under the name it had.
func TestMoveChangesTheCaseOfANameAndFailsHalfway(t *testing.T) {
	root := t.TempDir()
	if !caseBlind(t, root) {
		t.Skip("this file system tells capitals from small letters")
	}
	old, renamed := filepath.Join(root, "readme.txt"), filepath.Join(root, "README.txt")
	write(t, old, "r")

	refused := &fs.PathError{Op: "rename", Path: renamed, Err: fs.ErrPermission}
	third := ""
	fsys := faultFS{rename: func(oldname, newname string) error {
		if newname == renamed && oldname != old {
			third = filepath.Base(oldname)
			return refused // the step from the third name to the new one
		}
		return lazyRename(oldname, newname)
	}}
	h := &fake{t: t, recovery: []Recovery{SkipThis}}
	j := &Job{Handler: h, FS: fsys}
	if err := j.Move([]string{old}, renamed); err != nil {
		t.Fatal(err)
	}
	h.done()
	wantFailure(t, h.failures[0], "move", old, fs.ErrPermission)
	if got := names(t, root); !reflect.DeepEqual(got, []string{"readme.txt"}) {
		t.Errorf("names = %v, want the file back under its old name", got)
	}
	if len(j.Done) != 0 {
		t.Errorf("Done = %v", j.Done)
	}
	// Should the program be killed between the two steps, the user must be
	// able to find the file: not hidden, and next to where it was.
	if !strings.HasPrefix(third, "readme.txt.") {
		t.Errorf("the third name was %q, want one that begins with the old name", third)
	}
}

// A name can be too long to have anything added to it. Then any third name
// will do.
func TestMoveChangesTheCaseOfAVeryLongName(t *testing.T) {
	root := t.TempDir()
	if !caseBlind(t, root) {
		t.Skip("this file system tells capitals from small letters")
	}
	long := strings.Repeat("n", 250)
	old, renamed := filepath.Join(root, long), filepath.Join(root, strings.ToUpper(long))
	if err := os.WriteFile(old, []byte("x"), 0o644); err != nil {
		t.Skipf("this file system has no room for such a name: %v", err)
	}
	j := &Job{Handler: quiet(t), FS: faultFS{rename: lazyRename}}
	if err := j.Move([]string{old}, renamed); err != nil {
		t.Fatal(err)
	}
	if got := names(t, root); !reflect.DeepEqual(got, []string{strings.ToUpper(long)}) {
		t.Errorf("names = %.20q..., want the name in capitals", got)
	}
}

func TestMoveLink(t *testing.T) {
	root := t.TempDir()
	src, dst := mkdirAll(t, filepath.Join(root, "src")), mkdirAll(t, filepath.Join(root, "dst"))
	write(t, filepath.Join(src, "real"), "r")
	symlink(t, "real", filepath.Join(src, "link"))

	for name, fsys := range map[string]FS{"same disk": OS{}, "other disk": faultFS{rename: twoDisks(dst)}} {
		symlinkAgain(t, "real", filepath.Join(src, "link"))
		os.Remove(filepath.Join(dst, "link"))
		if err := (&Job{Handler: quiet(t), FS: fsys}).Move([]string{filepath.Join(src, "link")}, dst); err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		wantTree(t, root, "dst/", "dst/link -> real", "src/", "src/real=r")
	}
}

func symlinkAgain(t *testing.T, target, name string) {
	t.Helper()
	os.Remove(name)
	if err := os.Symlink(target, name); err != nil {
		t.Fatal(err)
	}
}

func TestMoveDirectoryOverAFile(t *testing.T) {
	root := t.TempDir()
	top := project(t, root)
	dst := filepath.Join(root, "dst")
	write(t, filepath.Join(dst, "proj"), "a file")

	h := &fake{t: t, recovery: []Recovery{SkipThis}}
	if err := (&Job{Handler: h}).Move([]string{top}, dst); err != nil {
		t.Fatal(err)
	}
	h.done()
	wantFailure(t, h.failures[0], "create directory", filepath.Join(dst, "proj"), ErrNotDir)
	wantTree(t, dst, "proj=a file")
	wantTree(t, filepath.Dir(top), projectTree...)
}

func TestMoveStopped(t *testing.T) {
	root, sources, dst := conflictSetup(t)
	h := &fake{t: t, answers: []Answer{Overwrite, Stop}}
	j := &Job{Handler: h}
	if err := j.Move(sources, dst); !errors.Is(err, ErrStopped) {
		t.Fatalf("Move = %v, want ErrStopped", err)
	}
	wantTree(t, filepath.Join(root, "src"), "b.txt=new b.txt", "c.txt=new c.txt")
	wantTree(t, dst, "a.txt=new a.txt", "b.txt=old b.txt", "c.txt=old c.txt")
	if !reflect.DeepEqual(j.Done, sources[:1]) {
		t.Errorf("Done = %v", j.Done)
	}
}
