// Part of go-commander.
// SPDX-License-Identifier: GPL-3.0-or-later

package fsops

import (
	"io/fs"
	"os"
	"path/filepath"
	"reflect"
	"testing"
)

// A link that is copied or moved onto the very file it points to must not
// replace that file: all that would be left is a link to itself.
func TestLinkOntoTheFileItPointsTo(t *testing.T) {
	for _, op := range []Op{Copying, Moving} {
		root := t.TempDir()
		left, right := mkdirAll(t, filepath.Join(root, "left")), mkdirAll(t, filepath.Join(root, "right"))
		write(t, filepath.Join(right, "report.txt"), "the only copy of the report")
		link := filepath.Join(left, "report.txt")
		symlink(t, filepath.Join("..", "right", "report.txt"), link)

		// The user would say "replace"; the job must not even ask.
		h := &fake{t: t, recovery: []Recovery{SkipThis}}
		j := &Job{Handler: h}
		var err error
		if op == Moving {
			err = j.Move([]string{link}, right)
		} else {
			err = j.Copy([]string{link}, right)
		}
		if err != nil {
			t.Fatalf("%v: %v", op, err)
		}
		h.done()
		if len(h.failures) != 1 {
			t.Fatalf("%v: %d failures, want 1", op, len(h.failures))
		}
		wantFailure(t, h.failures[0], op.String(), link, ErrSameFile)
		wantTree(t, root, "left/", "left/report.txt -> "+filepath.Join("..", "right", "report.txt"),
			"right/", "right/report.txt=the only copy of the report")
	}
}

// A link through a directory link counts as well: what matters is where the
// link leads, not how it is written.
func TestLinkOntoTheFileItPointsToByAnotherPath(t *testing.T) {
	root := t.TempDir()
	left, right := mkdirAll(t, filepath.Join(root, "left")), mkdirAll(t, filepath.Join(root, "right"))
	write(t, filepath.Join(right, "report.txt"), "the report")
	symlink(t, right, filepath.Join(root, "alias"))
	link := filepath.Join(left, "report.txt")
	symlink(t, filepath.Join(root, "alias", "report.txt"), link)

	h := &fake{t: t, recovery: []Recovery{SkipThis}}
	if err := (&Job{Handler: h}).Copy([]string{link}, right); err != nil {
		t.Fatal(err)
	}
	h.done()
	if read(t, filepath.Join(right, "report.txt")) != "the report" {
		t.Errorf("the report was replaced")
	}
}

// A link may replace another link that leads to the same place, and a file
// may replace a link that points to it: nothing is lost either way.
func TestLinkAndFileThatMayReplaceEachOther(t *testing.T) {
	root := t.TempDir()
	left, right := mkdirAll(t, filepath.Join(root, "left")), mkdirAll(t, filepath.Join(root, "right"))
	write(t, filepath.Join(root, "target"), "T")
	symlink(t, filepath.Join(root, "target"), filepath.Join(left, "a"))
	symlink(t, filepath.Join(root, "target"), filepath.Join(right, "a"))
	write(t, filepath.Join(left, "b"), "B")
	symlink(t, filepath.Join(left, "b"), filepath.Join(right, "b"))

	h := &fake{t: t, answers: []Answer{Overwrite, Overwrite}}
	if err := (&Job{Handler: h}).Copy([]string{filepath.Join(left, "a"), filepath.Join(left, "b")}, right); err != nil {
		t.Fatal(err)
	}
	h.done()
	wantTree(t, right, "a -> "+filepath.Join(root, "target"), "b=B")
	wantTree(t, left, "a -> "+filepath.Join(root, "target"), "b=B")
}

// Two sources that end up under one name: the second must not replace the
// first, whatever was said about replacing. For a move, the first is the
// only copy there is by then.
func TestTwoSourcesForOneName(t *testing.T) {
	for _, op := range []Op{Copying, Moving} {
		root := t.TempDir()
		dst := mkdirAll(t, filepath.Join(root, "dst"))
		first, second := filepath.Join(root, "a", "notes"), filepath.Join(root, "b", "notes")
		other := filepath.Join(root, "a", "other")
		write(t, first, "from a")
		write(t, second, "from b")
		write(t, other, "new")
		write(t, filepath.Join(dst, "other"), "old")

		// "Replace all" is given for a file that was there before. It does
		// not cover what the job itself brings.
		h := &fake{t: t, answers: []Answer{OverwriteAll}, recovery: []Recovery{SkipThis}}
		j := &Job{Handler: h}
		var err error
		if op == Moving {
			err = j.Move([]string{other, first, second}, dst)
		} else {
			err = j.Copy([]string{other, first, second}, dst)
		}
		if err != nil {
			t.Fatalf("%v: %v", op, err)
		}
		h.done()
		if len(h.failures) != 1 {
			t.Fatalf("%v: %d failures, want 1", op, len(h.failures))
		}
		wantFailure(t, h.failures[0], op.String(), second, ErrCollision)
		wantTree(t, dst, "notes=from a", "other=new")
		if read(t, second) != "from b" {
			t.Errorf("%v: the second file must stay where it was", op)
		}
		if !reflect.DeepEqual(j.Done, []string{other, first}) {
			t.Errorf("%v: Done = %v", op, j.Done)
		}
	}
}

func TestTheSameSourceTwice(t *testing.T) {
	root := t.TempDir()
	src, dst := filepath.Join(root, "x"), mkdirAll(t, filepath.Join(root, "dst"))
	write(t, src, "X")
	h := &fake{t: t, recovery: []Recovery{SkipThis}}
	if err := (&Job{Handler: h}).Copy([]string{src, src}, dst); err != nil {
		t.Fatal(err)
	}
	h.done()
	wantFailure(t, h.failures[0], "copy", src, ErrCollision)
	wantTree(t, dst, "x=X")
}

// The same for directories: what is merged into a directory that this job
// brought must not replace anything in it.
func TestTwoSourceDirectoriesForOneName(t *testing.T) {
	for _, tt := range []struct {
		name string
		fsys func(dst string) FS
	}{
		{"moved by renaming", func(string) FS { return OS{} }},
		{"moved to another disk", func(dst string) FS { return faultFS{rename: twoDisks(dst)} }},
	} {
		root := t.TempDir()
		dst := mkdirAll(t, filepath.Join(root, "dst"))
		write(t, filepath.Join(root, "a", "d", "same"), "from a")
		write(t, filepath.Join(root, "a", "d", "only-a"), "A")
		write(t, filepath.Join(root, "b", "d", "same"), "from b")
		write(t, filepath.Join(root, "b", "d", "only-b"), "B")
		write(t, filepath.Join(root, "a", "other"), "new")
		write(t, filepath.Join(dst, "other"), "old")

		h := &fake{t: t, answers: []Answer{OverwriteAll}, recovery: []Recovery{SkipThis}}
		j := &Job{Handler: h, FS: tt.fsys(dst)}
		sources := []string{filepath.Join(root, "a", "other"), filepath.Join(root, "a", "d"), filepath.Join(root, "b", "d")}
		if err := j.Move(sources, dst); err != nil {
			t.Fatalf("%s: %v", tt.name, err)
		}
		h.done()
		if len(h.failures) != 1 {
			t.Fatalf("%s: %d failures, want 1: %v", tt.name, len(h.failures), h.failures)
		}
		wantFailure(t, h.failures[0], "move", filepath.Join(root, "b", "d", "same"), ErrCollision)
		wantTree(t, dst, "d/", "d/only-a=A", "d/only-b=B", "d/same=from a", "other=new")
		// What could not be merged stays, with the directory that holds it.
		wantTree(t, filepath.Join(root, "b"), "d/", "d/same=from b")
	}
}

func TestTwoSourcesForOneNameThatDifferInCapitals(t *testing.T) {
	root := t.TempDir()
	if !caseBlind(t, root) {
		t.Skip("this file system tells capitals from small letters")
	}
	for _, pair := range [][2]string{
		{"Makefile", "makefile"},
		// Greek has two small letters for one capital sigma. A rule of
		// thumb such as "make all letters small" keeps them apart.
		{"\u039f\u0394\u039f\u03a3.txt", "\u03bf\u03b4\u03bf\u03c2.txt"},
	} {
		dir := t.TempDir()
		write(t, filepath.Join(dir, pair[0]), "")
		if _, err := os.Stat(filepath.Join(dir, pair[1])); err != nil {
			t.Logf("%q and %q are two names here", pair[0], pair[1])
			continue
		}
		dst := mkdirAll(t, filepath.Join(dir, "dst"))
		first, second := filepath.Join(dir, "a", pair[0]), filepath.Join(dir, "b", pair[1])
		write(t, first, "from a")
		write(t, second, "from b")

		h := &fake{t: t, recovery: []Recovery{SkipThis}}
		j := &Job{Handler: h}
		if err := j.Move([]string{first, second}, dst); err != nil {
			t.Fatal(err)
		}
		h.done()
		if len(h.failures) != 1 {
			t.Fatalf("%q: %d failures, want 1", pair, len(h.failures))
		}
		wantFailure(t, h.failures[0], "move", second, ErrCollision)
		if read(t, filepath.Join(dst, pair[0])) != "from a" || read(t, second) != "from b" {
			t.Errorf("%q: a file was lost", pair)
		}
	}
}

// formBlind reports whether dir takes the two ways to write an accented
// letter, in one piece or as a letter and an accent, for one name.
func formBlind(t *testing.T, dir string) bool {
	t.Helper()
	write(t, filepath.Join(dir, "prob\u00e9"), "")
	defer os.Remove(filepath.Join(dir, "prob\u00e9"))
	_, err := os.Stat(filepath.Join(dir, "probe\u0301"))
	return err == nil
}

// Two names can be one file without having the same letters: here an
// accented letter is written in two ways, which are one name on a Mac. No
// comparing of names finds that out. The number of the file does.
func TestTwoSourcesForOneNameThatDifferInUnicodeForm(t *testing.T) {
	root := t.TempDir()
	if !formBlind(t, root) {
		t.Skip("this file system takes the two ways to write an accented letter for two names")
	}
	if forgetfulMode() {
		t.Skip("this is what the numbers of files are for, and here they are not to be trusted")
	}
	dst := mkdirAll(t, filepath.Join(root, "dst"))
	first, second := filepath.Join(root, "a", "caf\u00e9"), filepath.Join(root, "b", "cafe\u0301")
	write(t, first, "from a")
	write(t, second, "from b")

	h := &fake{t: t, recovery: []Recovery{SkipThis}}
	j := &Job{Handler: h}
	if err := j.Move([]string{first, second}, dst); err != nil {
		t.Fatal(err)
	}
	h.done()
	wantFailure(t, h.failures[0], "move", second, ErrCollision)
	if read(t, filepath.Join(dst, "caf\u00e9")) != "from a" || read(t, second) != "from b" {
		t.Errorf("a file was lost")
	}
}

// The same for two directories whose names differ in capitals: where that is
// one name, the second is merged into the first, and what the first brought
// must stay.
func TestTwoSourceDirectoriesThatDifferInCapitals(t *testing.T) {
	root := t.TempDir()
	if !caseBlind(t, root) {
		t.Skip("this file system tells capitals from small letters")
	}
	dst := mkdirAll(t, filepath.Join(root, "dst"))
	write(t, filepath.Join(root, "a", "Docs", "notes"), "from a")
	write(t, filepath.Join(root, "b", "docs", "notes"), "from b")
	write(t, filepath.Join(root, "b", "docs", "more"), "more")

	h := &fake{t: t, recovery: []Recovery{SkipThis}}
	j := &Job{Handler: h}
	if err := j.Move([]string{filepath.Join(root, "a", "Docs"), filepath.Join(root, "b", "docs")}, dst); err != nil {
		t.Fatal(err)
	}
	h.done()
	wantFailure(t, h.failures[0], "move", filepath.Join(root, "b", "docs", "notes"), ErrCollision)
	if read(t, filepath.Join(dst, "Docs", "notes")) != "from a" || read(t, filepath.Join(dst, "Docs", "more")) != "more" {
		t.Errorf("the directories were not merged as they should be")
	}
	wantTree(t, filepath.Join(root, "b"), "docs/", "docs/notes=from b")
}

// Where capitals do count, "Makefile" and "makefile" are two files, and the
// second of them is no business of the job's first: a file of that name that
// was there before is replaced if the user says so.
func TestNamesThatDifferInCapitalsWhereThatCounts(t *testing.T) {
	root := t.TempDir()
	if caseBlind(t, root) {
		t.Skip("this file system does not tell capitals from small letters")
	}
	dst := mkdirAll(t, filepath.Join(root, "dst"))
	src := mkdirAll(t, filepath.Join(root, "src"))
	write(t, filepath.Join(src, "Makefile"), "new M")
	write(t, filepath.Join(src, "makefile"), "new m")
	write(t, filepath.Join(src, "Docs", "f"), "new D")
	write(t, filepath.Join(src, "docs", "f"), "new d")
	write(t, filepath.Join(dst, "makefile"), "old m")
	write(t, filepath.Join(dst, "docs", "f"), "old d")

	h := &fake{t: t, answers: []Answer{Overwrite, Overwrite}}
	j := &Job{Handler: h}
	sources := []string{
		filepath.Join(src, "Makefile"), filepath.Join(src, "makefile"),
		filepath.Join(src, "Docs"), filepath.Join(src, "docs"),
	}
	if err := j.Move(sources, dst); err != nil {
		t.Fatal(err)
	}
	h.done()
	if len(h.failures) != 0 {
		t.Fatalf("failures: %v", h.failures)
	}
	wantTree(t, dst, "Docs/", "Docs/f=new D", "Makefile=new M", "docs/", "docs/f=new d", "makefile=new m")
	wantTree(t, src)
}

// A link in the destination is not a directory to merge into, wherever it
// leads: it could lead back into what is being copied.
func TestDirectoryIsNotMergedThroughALink(t *testing.T) {
	for _, op := range []Op{Copying, Moving} {
		root := t.TempDir()
		src, dst := filepath.Join(root, "S"), filepath.Join(root, "D")
		write(t, filepath.Join(src, "a", "sub", "in", "deep.txt"), "deep")
		write(t, filepath.Join(src, "a", "sub", "f.txt"), "f")
		write(t, filepath.Join(src, "a", "top.txt"), "top")
		mkdir(t, filepath.Join(dst, "a"))
		symlink(t, filepath.Join(src, "a", "sub", "in"), filepath.Join(dst, "a", "sub"))

		h := &fake{t: t, recovery: []Recovery{SkipThis}}
		j := &Job{Handler: h}
		var err error
		if op == Moving {
			err = j.Move([]string{filepath.Join(src, "a")}, dst)
		} else {
			err = j.Copy([]string{filepath.Join(src, "a")}, dst)
		}
		if err != nil {
			t.Fatalf("%v: %v", op, err)
		}
		h.done()
		if len(h.failures) != 1 {
			t.Fatalf("%v: %d failures, want 1: %v", op, len(h.failures), h.failures)
		}
		wantFailure(t, h.failures[0], "create directory", filepath.Join(dst, "a", "sub"), ErrNotDir)
		// The part that could not go stays whole, and nothing was put into it.
		wantTree(t, filepath.Join(src, "a", "sub"), "f.txt=f", "in/", "in/deep.txt=deep")
		if read(t, filepath.Join(dst, "a", "top.txt")) != "top" {
			t.Errorf("%v: the rest of the directory was not transferred", op)
		}
	}
}

// Should a job ever meet, among its sources, a directory that it made itself,
// it is copying its own output, and that has no end.
func TestDirectoryThatTheJobMadeIsNotASource(t *testing.T) {
	root := t.TempDir()
	src, dst := mkdirAll(t, filepath.Join(root, "src")), filepath.Join(root, "dst")
	write(t, filepath.Join(src, "f"), "f")
	info, err := os.Lstat(src)
	if err != nil {
		t.Fatal(err)
	}

	h := &fake{t: t, recovery: []Recovery{SkipThis}}
	j := &Job{Handler: h, FS: OS{}}
	j.own.add(src, info) // as if the job had made it
	if err := j.dir(Copying, src, dst, info); err != errSkipped {
		t.Fatalf("dir = %v, want it skipped", err)
	}
	wantFailure(t, h.failures[0], "copy", src, ErrIntoItself)
	if exists(dst) {
		t.Errorf("the copy was started")
	}
}

func TestIntoItselfWithRelativePaths(t *testing.T) {
	root := t.TempDir()
	write(t, filepath.Join(root, "d", "f"), "f")
	t.Chdir(root)
	h := &fake{t: t, recovery: []Recovery{SkipThis}}
	if err := (&Job{Handler: h}).Copy([]string{"d"}, filepath.Join("d", "sub")+string(filepath.Separator)); err != nil {
		t.Fatal(err)
	}
	h.done()
	wantFailure(t, h.failures[0], "copy", "d", ErrIntoItself)
	wantTree(t, root, "d/", "d/f=f")

	// The same from inside the directory, where its name is two levels up.
	mkdir(t, filepath.Join(root, "d", "inner"))
	t.Chdir(filepath.Join(root, "d", "inner"))
	up := filepath.Join("..", "..", "d")
	h = &fake{t: t, recovery: []Recovery{SkipThis}}
	if err := (&Job{Handler: h}).Copy([]string{up}, "new"+string(filepath.Separator)); err != nil {
		t.Fatal(err)
	}
	h.done()
	if len(h.failures) != 1 {
		t.Fatalf("%d failures, want 1", len(h.failures))
	}
	wantFailure(t, h.failures[0], "copy", up, ErrIntoItself)
	wantTree(t, root, "d/", "d/f=f", "d/inner/")
}

// On Windows a name that ends in a dot or a blank cannot be reached by the
// usual means: the system drops the ending and acts on the neighbour that
// has the name without it. Such files are refused there, whatever the
// operation. (The test makes any system behave as if it were Windows.)
func TestNamesThatWindowsCannotTellApart(t *testing.T) {
	root := t.TempDir()
	dst := mkdirAll(t, filepath.Join(root, "dst"))
	neighbour := filepath.Join(root, "report")
	write(t, neighbour, "the neighbour")
	odd := filepath.Join(root, "report.")
	if err := os.WriteFile(odd, []byte("the odd one"), 0o644); err != nil {
		t.Skipf("this system cannot make such a file: %v", err)
	}
	if read(t, neighbour) != "the neighbour" {
		t.Skip("this system takes the two names for one")
	}

	for name, run := range map[string]func(*Job) error{
		"delete": func(j *Job) error { return j.Delete(asListed(odd)) },
		"copy":   func(j *Job) error { return j.Copy([]string{odd}, dst) },
		"move":   func(j *Job) error { return j.Move([]string{odd}, dst) },
	} {
		h := &fake{t: t, recovery: []Recovery{SkipThis}}
		j := &Job{Handler: h, dropsEndings: true}
		if err := run(j); err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		h.done()
		if len(h.failures) != 1 {
			t.Fatalf("%s: %d failures, want 1", name, len(h.failures))
		}
		wantFailure(t, h.failures[0], name, odd, ErrUnsafeName)
		wantTree(t, root, "dst/", "report=the neighbour", "report.=the odd one")
	}

	// Elsewhere the name is a name like any other.
	j := &Job{Handler: quiet(t)}
	if err := j.Delete(asListed(odd)); err != nil {
		t.Fatal(err)
	}
	wantTree(t, root, "dst/", "report=the neighbour")
}

func TestUnsafeName(t *testing.T) {
	for name, want := range map[string]bool{
		"report.": true, "report ": true, "a.b.": true, " ": true, "...": true,
		"report": false, "report.txt": false, ".hidden": false, " leading": false, ".": false, "..": false, "": false,
	} {
		if got := unsafeName(name); got != want {
			t.Errorf("unsafeName(%q) = %v, want %v", name, got, want)
		}
	}
}

// strictRename is a Rename as Windows has it: it refuses, as a lack of
// permission, to put a file onto a link or onto a file that is read-only.
func strictRename(oldname, newname string) error {
	if inWay, err := os.Lstat(newname); err == nil &&
		(inWay.Mode()&fs.ModeSymlink != 0 || (inWay.Mode().IsRegular() && inWay.Mode().Perm()&0o200 == 0)) {
		return &os.LinkError{Op: "rename", Old: oldname, New: newname, Err: fs.ErrPermission}
	}
	return os.Rename(oldname, newname)
}

// The user has agreed to replace what is in the way. Where the system does
// not rename onto such a thing, the job makes way for the new file itself.
func TestReplacingWhatTheSystemWillNotRenameOnto(t *testing.T) {
	for _, op := range []Op{Copying, Moving} {
		root := t.TempDir()
		src, dst := mkdirAll(t, filepath.Join(root, "src")), mkdirAll(t, filepath.Join(root, "dst"))
		write(t, filepath.Join(src, "over-link"), "new 1")
		write(t, filepath.Join(src, "over-read-only"), "new 2")
		symlink(t, "elsewhere", filepath.Join(src, "link-over-link"))
		write(t, filepath.Join(dst, "kept", "inside.txt"), "must stay")
		symlink(t, "kept", filepath.Join(dst, "over-link")) // a link to a directory
		writeMode(t, filepath.Join(dst, "over-read-only"), "old", 0o444)
		symlink(t, "kept", filepath.Join(dst, "link-over-link"))

		h := &fake{t: t, answers: []Answer{OverwriteAll}}
		j := &Job{Handler: h, FS: faultFS{rename: strictRename}}
		sources := []string{filepath.Join(src, "link-over-link"), filepath.Join(src, "over-link"), filepath.Join(src, "over-read-only")}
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
		if len(h.failures) != 0 {
			t.Fatalf("%v: failures: %v", op, h.failures)
		}
		wantTree(t, dst,
			"kept/", "kept/inside.txt=must stay",
			"link-over-link -> elsewhere", "over-link=new 1", "over-read-only=new 2")
		if len(j.Done) != 3 {
			t.Errorf("%v: Done = %v", op, j.Done)
		}
		noLeftovers(t, root)
	}
}

// If way cannot be made either, the failure is the one the system gave, and
// nothing is lost.
func TestReplacingFailsWhenWayCannotBeMade(t *testing.T) {
	root := t.TempDir()
	src, dst := filepath.Join(root, "src", "name"), mkdirAll(t, filepath.Join(root, "dst"))
	write(t, src, "new")
	write(t, filepath.Join(dst, "kept", "inside.txt"), "must stay")
	symlink(t, "kept", filepath.Join(dst, "name"))

	fsys := faultFS{rename: strictRename, remove: func(name string) error {
		if name == filepath.Join(dst, "name") {
			return &fs.PathError{Op: "remove", Path: name, Err: fs.ErrPermission}
		}
		return os.Remove(name)
	}}
	h := &fake{t: t, answers: []Answer{Overwrite}, recovery: []Recovery{SkipThis}}
	j := &Job{Handler: h, FS: fsys}
	if err := j.Copy([]string{src}, dst); err != nil {
		t.Fatal(err)
	}
	h.done()
	wantFailure(t, h.failures[0], "copy", src, fs.ErrPermission)
	wantTree(t, dst, "kept/", "kept/inside.txt=must stay", "name -> kept")
	noLeftovers(t, root)
}
