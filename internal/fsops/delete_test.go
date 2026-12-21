// Part of go-commander.
// SPDX-License-Identifier: GPL-3.0-or-later

package fsops

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"reflect"
	"testing"
)

func TestDeleteFile(t *testing.T) {
	root := t.TempDir()
	a, b := filepath.Join(root, "a.txt"), filepath.Join(root, "b.txt")
	write(t, a, "A")
	write(t, b, "B")

	h := quiet(t)
	j := &Job{Handler: h}
	if err := j.Delete(asListed(a)); err != nil {
		t.Fatal(err)
	}
	wantTree(t, root, "b.txt=B")
	if j.Files != 1 || !reflect.DeepEqual(j.Done, []string{a}) {
		t.Errorf("Files = %d, Done = %v", j.Files, j.Done)
	}
	if !reflect.DeepEqual(h.work, []string{"delete " + a}) {
		t.Errorf("reported work %v", h.work)
	}
}

func TestDeleteTree(t *testing.T) {
	root := t.TempDir()
	top := project(t, root)
	write(t, filepath.Join(top, ".hidden"), "h")
	writeMode(t, filepath.Join(top, "code", "readonly.txt"), "ro", 0o444)
	write(t, filepath.Join(root, "src", "other.txt"), "stays")

	j := &Job{Handler: quiet(t)}
	if err := j.Delete(asListed(top)); err != nil {
		t.Fatal(err)
	}
	wantTree(t, filepath.Join(root, "src"), "other.txt=stays")
	if j.Files != 5 || j.Dirs != 4 {
		t.Errorf("counted %d files and %d directories, want 5 and 4", j.Files, j.Dirs)
	}
}

// Deleting a link must never reach what the link points to.
func TestDeleteLinkLeavesItsTargetAlone(t *testing.T) {
	root := t.TempDir()
	write(t, filepath.Join(root, "real", "precious.txt"), "p")
	write(t, filepath.Join(root, "file.txt"), "f")
	symlink(t, "real", filepath.Join(root, "to-dir"))
	symlink(t, "file.txt", filepath.Join(root, "to-file"))
	symlink(t, "nowhere", filepath.Join(root, "dangling"))
	mkdir(t, filepath.Join(root, "tree"))
	symlink(t, filepath.Join("..", "real"), filepath.Join(root, "tree", "inner"))

	j := &Job{Handler: quiet(t)}
	err := j.Delete(asListed(
		filepath.Join(root, "to-dir"), filepath.Join(root, "to-file"),
		filepath.Join(root, "dangling"), filepath.Join(root, "tree"),
	))
	if err != nil {
		t.Fatal(err)
	}
	wantTree(t, root, "file.txt=f", "real/", "real/precious.txt=p")
}

func TestDeleteFailure(t *testing.T) {
	root := t.TempDir()
	top := project(t, root)
	stuck := filepath.Join(top, "code", "main.go")
	other := filepath.Join(root, "src", "other.txt")
	write(t, other, "o")

	fsys := faultFS{remove: func(name string) error {
		if name == stuck {
			return &fs.PathError{Op: "remove", Path: name, Err: fs.ErrPermission}
		}
		return os.Remove(name)
	}}
	h := &fake{t: t, recovery: []Recovery{Retry, SkipThis}}
	j := &Job{Handler: h, FS: fsys}
	if err := j.Delete(asListed(top, other)); err != nil {
		t.Fatal(err)
	}
	h.done()
	wantFailure(t, h.failures[0], "delete", stuck, fs.ErrPermission)
	// What holds the file that would not go stays; everything else is gone.
	wantTree(t, filepath.Join(root, "src"), "proj/", "proj/code/", "proj/code/main.go=m")
	if !reflect.DeepEqual(j.Done, []string{other}) {
		t.Errorf("Done = %v, want only %s", j.Done, other)
	}
}

func TestDeleteStopped(t *testing.T) {
	root := t.TempDir()
	var paths []string
	for _, name := range []string{"a", "b", "c"} {
		write(t, filepath.Join(root, name), name)
		paths = append(paths, filepath.Join(root, name))
	}
	h := &fake{t: t, stopAt: 2}
	j := &Job{Handler: h}
	if err := j.Delete(asListed(paths...)); !errors.Is(err, ErrStopped) {
		t.Fatalf("Delete = %v, want ErrStopped", err)
	}
	wantTree(t, root, "b=b", "c=c")
	if !reflect.DeepEqual(j.Done, paths[:1]) {
		t.Errorf("Done = %v", j.Done)
	}
}

func TestDeleteWhatIsAlreadyGone(t *testing.T) {
	root := t.TempDir()
	gone := filepath.Join(root, "gone")
	j := &Job{Handler: quiet(t)}
	if err := j.Delete(asListed(gone)); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(j.Done, []string{gone}) {
		t.Errorf("Done = %v: what is gone is as deleted as it gets", j.Done)
	}
}

// A file that someone else deletes just before the job does is not a failure.
func TestDeleteWhatGoesAwayInTheMeantime(t *testing.T) {
	root := t.TempDir()
	a := filepath.Join(root, "a")
	write(t, a, "a")

	fsys := faultFS{remove: func(name string) error {
		os.Remove(name)
		return &fs.PathError{Op: "remove", Path: name, Err: fs.ErrNotExist}
	}}
	j := &Job{Handler: quiet(t), FS: fsys}
	if err := j.Delete(asListed(a)); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(j.Done, []string{a}) || j.Files != 1 {
		t.Errorf("Done = %v, Files = %d", j.Done, j.Files)
	}
}

func TestDeleteUnreadableDirectory(t *testing.T) {
	if noPermissions() {
		t.Skip("needs a directory that cannot be read")
	}
	root := t.TempDir()
	locked := filepath.Join(root, "locked")
	write(t, filepath.Join(locked, "f"), "f")
	if err := os.Chmod(locked, 0); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.Chmod(locked, 0o755) })

	h := &fake{t: t, recovery: []Recovery{SkipThis}}
	j := &Job{Handler: h}
	if err := j.Delete(asListed(locked)); err != nil {
		t.Fatal(err)
	}
	h.done()
	wantFailure(t, h.failures[0], "delete", locked, fs.ErrPermission)
	if !exists(locked) || len(j.Done) != 0 {
		t.Errorf("the directory is gone or counted as done")
	}
}

// The user agreed to delete what a list showed. A file that has since become
// a directory is not deleted: that would delete a tree nobody was asked
// about.
func TestDeleteRefusesWhatBecameADirectory(t *testing.T) {
	root := t.TempDir()
	out, other := filepath.Join(root, "out"), filepath.Join(root, "other")
	write(t, filepath.Join(out, "deep", "precious.txt"), "p") // a directory now
	write(t, other, "o")

	h := &fake{t: t, recovery: []Recovery{SkipThis}}
	j := &Job{Handler: h}
	// The list showed two files.
	if err := j.Delete([]Target{{Path: out}, {Path: other}}); err != nil {
		t.Fatal(err)
	}
	h.done()
	wantFailure(t, h.failures[0], "delete", out, ErrBecameDir)
	wantTree(t, root, "out/", "out/deep/", "out/deep/precious.txt=p")
	if !reflect.DeepEqual(j.Done, []string{other}) || j.Files != 1 || j.Dirs != 0 {
		t.Errorf("Done = %v, %d files, %d directories; want only the other file", j.Done, j.Files, j.Dirs)
	}
}

// And a directory that has become something else is not deleted either: it
// is not what the user looked at.
func TestDeleteRefusesWhatIsNoLongerADirectory(t *testing.T) {
	root := t.TempDir()
	file, link := filepath.Join(root, "file"), filepath.Join(root, "link")
	write(t, file, "f")
	write(t, filepath.Join(root, "real", "precious.txt"), "p")
	symlink(t, "real", link) // a link to a directory is not a directory

	h := &fake{t: t, recovery: []Recovery{SkipThis, SkipThis}}
	j := &Job{Handler: h}
	// The list showed two directories.
	if err := j.Delete([]Target{{Path: file, Dir: true}, {Path: link, Dir: true}}); err != nil {
		t.Fatal(err)
	}
	h.done()
	wantFailure(t, h.failures[0], "delete", file, ErrNoLongerDir)
	wantFailure(t, h.failures[1], "delete", link, ErrNoLongerDir)
	wantTree(t, root, "file=f", "link -> real", "real/", "real/precious.txt=p")
	if len(j.Done) != 0 {
		t.Errorf("Done = %v", j.Done)
	}
}

// Trying again looks again.
func TestDeleteAfterItIsAsListedAgain(t *testing.T) {
	root := t.TempDir()
	out := filepath.Join(root, "out")
	mkdir(t, out)

	h := &fake{t: t, recovery: []Recovery{Retry}}
	h.onFail = func(error) { // the user puts the file back and tries again
		if err := os.Remove(out); err != nil {
			t.Fatal(err)
		}
		write(t, out, "a file again")
	}
	j := &Job{Handler: h}
	if err := j.Delete([]Target{{Path: out}}); err != nil {
		t.Fatal(err)
	}
	h.done()
	wantFailure(t, h.failures[0], "delete", out, ErrBecameDir)
	wantTree(t, root)
	if !reflect.DeepEqual(j.Done, []string{out}) || j.Files != 1 {
		t.Errorf("Done = %v, %d files", j.Done, j.Files)
	}
}

// What is inside a directory is deleted whatever it is: "with everything in
// it" was the question.
func TestDeleteAsksNothingAboutWhatIsInside(t *testing.T) {
	root := t.TempDir()
	top := project(t, root)
	j := &Job{Handler: quiet(t)}
	if err := j.Delete([]Target{{Path: top, Dir: true}}); err != nil {
		t.Fatal(err)
	}
	if exists(top) {
		t.Errorf("the directory is still there")
	}
}
