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
	if err := j.Delete([]string{a}); err != nil {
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
	if err := j.Delete([]string{top}); err != nil {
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
	err := j.Delete([]string{
		filepath.Join(root, "to-dir"), filepath.Join(root, "to-file"),
		filepath.Join(root, "dangling"), filepath.Join(root, "tree"),
	})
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
	if err := j.Delete([]string{top, other}); err != nil {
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
	if err := j.Delete(paths); !errors.Is(err, ErrStopped) {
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
	if err := j.Delete([]string{gone}); err != nil {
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
	if err := j.Delete([]string{a}); err != nil {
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
	if err := j.Delete([]string{locked}); err != nil {
		t.Fatal(err)
	}
	h.done()
	wantFailure(t, h.failures[0], "delete", locked, fs.ErrPermission)
	if !exists(locked) || len(j.Done) != 0 {
		t.Errorf("the directory is gone or counted as done")
	}
}
