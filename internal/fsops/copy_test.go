// Part of go-commander.
// SPDX-License-Identifier: GPL-3.0-or-later

package fsops

import (
	"bytes"
	"errors"
	"io/fs"
	"math/rand/v2"
	"os"
	"path/filepath"
	"reflect"
	"runtime"
	"sync"
	"testing"
)

// keepsModes reports whether the file system the tests work on keeps the
// permissions that a file is given. Windows keeps one of them, and FAT, the
// file system of memory sticks, has no place for any.
var keepsModes = sync.OnceValue(func() bool {
	f, err := os.CreateTemp("", "modes")
	if err != nil {
		return false
	}
	defer os.Remove(f.Name())
	f.Close()
	if os.Chmod(f.Name(), 0o640) != nil {
		return false
	}
	info, err := os.Stat(f.Name())
	return err == nil && info.Mode().Perm() == 0o640
})

// noPermissions reports whether permissions are of no use to a test that
// wants to make a file unreadable.
func noPermissions() bool { return !keepsModes() || os.Getuid() == 0 }

func TestCopyFileIntoDirectory(t *testing.T) {
	root := t.TempDir()
	src, dst := filepath.Join(root, "src", "a.txt"), filepath.Join(root, "dst")
	writeMode(t, src, "hello", 0o640)
	mkdir(t, dst)

	h := quiet(t)
	j := &Job{Handler: h}
	if err := j.Copy([]string{src}, dst); err != nil {
		t.Fatal(err)
	}

	wantTree(t, dst, "a.txt=hello")
	wantTree(t, filepath.Dir(src), "a.txt=hello")
	info, err := os.Stat(filepath.Join(dst, "a.txt"))
	if err != nil {
		t.Fatal(err)
	}
	if !info.ModTime().Equal(stamp) {
		t.Errorf("the copy is dated %v, want the date of the original, %v", info.ModTime(), stamp)
	}
	if keepsModes() && info.Mode().Perm() != 0o640 {
		t.Errorf("the copy has permissions %v, want those of the original", info.Mode().Perm())
	}
	if j.Files != 1 || j.Dirs != 0 || j.Bytes != 5 {
		t.Errorf("counted %d files, %d directories, %d bytes", j.Files, j.Dirs, j.Bytes)
	}
	if !reflect.DeepEqual(j.Done, []string{src}) {
		t.Errorf("Done = %v", j.Done)
	}
	if want := []string{"copy " + src + " -> " + filepath.Join(dst, "a.txt")}; !reflect.DeepEqual(h.work, want) {
		t.Errorf("reported work %v, want %v", h.work, want)
	}
	noLeftovers(t, root)
}

func TestCopyDestinations(t *testing.T) {
	sep := string(filepath.Separator)
	tests := []struct {
		name    string
		sources []string
		dest    string
		want    []string // what the directory "out" holds afterwards
	}{
		{"a file into a directory that exists", []string{"a.txt"}, "dir",
			[]string{"dir/", "dir/a.txt=A"}},
		{"a file under a new name", []string{"a.txt"}, "b.txt",
			[]string{"b.txt=A", "dir/"}},
		{"a file under a new name in a directory that is not there yet", []string{"a.txt"}, filepath.Join("new", "deep", "b.txt"),
			[]string{"dir/", "new/", "new/deep/", "new/deep/b.txt=A"}},
		{"a destination that ends in a separator is a directory", []string{"a.txt"}, "new" + sep,
			[]string{"dir/", "new/", "new/a.txt=A"}},
		{"several files go into the destination, which is created", []string{"a.txt", "b.txt"}, "new",
			[]string{"dir/", "new/", "new/a.txt=A", "new/b.txt=B"}},
		{"a directory into a directory that exists", []string{"d"}, "dir",
			[]string{"dir/", "dir/d/", "dir/d/x.txt=X"}},
		{"a directory under a new name", []string{"d"}, "e",
			[]string{"dir/", "e/", "e/x.txt=X"}},
		{"a directory and a file", []string{"d", "a.txt"}, "dir",
			[]string{"dir/", "dir/a.txt=A", "dir/d/", "dir/d/x.txt=X"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			root := t.TempDir()
			in, out := filepath.Join(root, "in"), filepath.Join(root, "out")
			write(t, filepath.Join(in, "a.txt"), "A")
			write(t, filepath.Join(in, "b.txt"), "B")
			write(t, filepath.Join(in, "d", "x.txt"), "X")
			mkdir(t, filepath.Join(out, "dir"))

			var sources []string
			for _, s := range tt.sources {
				sources = append(sources, filepath.Join(in, s))
			}
			j := &Job{Handler: quiet(t)}
			if err := j.Copy(sources, filepath.Join(out, tt.dest)+trailing(tt.dest)); err != nil {
				t.Fatal(err)
			}
			wantTree(t, out, tt.want...)
			wantTree(t, in, "a.txt=A", "b.txt=B", "d/", "d/x.txt=X")
			if !reflect.DeepEqual(j.Done, sources) {
				t.Errorf("Done = %v, want every source", j.Done)
			}
			noLeftovers(t, root)
		})
	}
}

// trailing returns the separator a path ends in, which filepath.Join drops.
func trailing(path string) string {
	if n := len(path); n > 0 && os.IsPathSeparator(path[n-1]) {
		return string(filepath.Separator)
	}
	return ""
}

func TestCopyRelativeNamesAreResolvedByTheCaller(t *testing.T) {
	// The job works with the paths it is given; it adds nothing to them.
	root := t.TempDir()
	write(t, filepath.Join(root, "a.txt"), "A")
	t.Chdir(root)
	j := &Job{Handler: quiet(t)}
	if err := j.Copy([]string{"a.txt"}, "b.txt"); err != nil {
		t.Fatal(err)
	}
	wantTree(t, root, "a.txt=A", "b.txt=A")
}

func conflictSetup(t *testing.T) (root string, sources []string, dst string) {
	t.Helper()
	root = t.TempDir()
	dst = filepath.Join(root, "dst")
	for _, name := range []string{"a.txt", "b.txt", "c.txt"} {
		write(t, filepath.Join(root, "src", name), "new "+name)
		write(t, filepath.Join(dst, name), "old "+name)
		sources = append(sources, filepath.Join(root, "src", name))
	}
	return root, sources, dst
}

func TestCopyConflicts(t *testing.T) {
	tests := []struct {
		name    string
		answers []Answer
		want    []string
		done    int // how many sources were completed
		stopped bool
	}{
		{"overwrite each", []Answer{Overwrite, Overwrite, Overwrite},
			[]string{"a.txt=new a.txt", "b.txt=new b.txt", "c.txt=new c.txt"}, 3, false},
		{"skip each", []Answer{Skip, Skip, Skip},
			[]string{"a.txt=old a.txt", "b.txt=old b.txt", "c.txt=old c.txt"}, 0, false},
		{"mixed", []Answer{Skip, Overwrite, Skip},
			[]string{"a.txt=old a.txt", "b.txt=new b.txt", "c.txt=old c.txt"}, 1, false},
		{"overwrite all is asked once", []Answer{OverwriteAll},
			[]string{"a.txt=new a.txt", "b.txt=new b.txt", "c.txt=new c.txt"}, 3, false},
		{"skip all is asked once", []Answer{SkipAll},
			[]string{"a.txt=old a.txt", "b.txt=old b.txt", "c.txt=old c.txt"}, 0, false},
		{"overwrite all after a skip", []Answer{Skip, OverwriteAll},
			[]string{"a.txt=old a.txt", "b.txt=new b.txt", "c.txt=new c.txt"}, 2, false},
		{"stop leaves the rest alone", []Answer{Overwrite, Stop},
			[]string{"a.txt=new a.txt", "b.txt=old b.txt", "c.txt=old c.txt"}, 1, true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			root, sources, dst := conflictSetup(t)
			h := &fake{t: t, answers: tt.answers}
			j := &Job{Handler: h}
			err := j.Copy(sources, dst)
			if stopped := errors.Is(err, ErrStopped); stopped != tt.stopped || (err != nil && !stopped) {
				t.Errorf("Copy = %v, want stopped=%v", err, tt.stopped)
			}
			h.done()
			wantTree(t, dst, tt.want...)
			if len(j.Done) != tt.done {
				t.Errorf("Done = %v, want %d sources", j.Done, tt.done)
			}
			noLeftovers(t, root)
		})
	}
}

func TestCopyConflictTellsBothSides(t *testing.T) {
	root := t.TempDir()
	src, dst := filepath.Join(root, "src", "a.txt"), filepath.Join(root, "dst", "a.txt")
	write(t, src, "four")
	write(t, dst, "sixsix")

	h := &fake{t: t, answers: []Answer{Skip}}
	if err := (&Job{Handler: h}).Copy([]string{src}, filepath.Dir(dst)); err != nil {
		t.Fatal(err)
	}
	if len(h.conflicts) != 1 {
		t.Fatalf("%d questions, want 1", len(h.conflicts))
	}
	c := h.conflicts[0]
	if c.Source != src || c.Dest != dst || c.SourceInfo.Size() != 4 || c.DestInfo.Size() != 6 {
		t.Errorf("conflict = %s (%d bytes) -> %s (%d bytes)", c.Source, c.SourceInfo.Size(), c.Dest, c.DestInfo.Size())
	}
}

func TestCopyOntoItself(t *testing.T) {
	root := t.TempDir()
	a := filepath.Join(root, "a.txt")
	write(t, a, "precious")

	for name, dest := range map[string]string{"into its own directory": root, "under its own name": a} {
		h := &fake{t: t, recovery: []Recovery{SkipThis}}
		j := &Job{Handler: h}
		if err := j.Copy([]string{a}, dest); err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		h.done()
		if len(h.failures) != 1 {
			t.Fatalf("%s: %d failures reported, want 1", name, len(h.failures))
		}
		wantFailure(t, h.failures[0], "copy", a, ErrSameFile)
		if len(j.Done) != 0 {
			t.Errorf("%s: Done = %v", name, j.Done)
		}
		wantTree(t, root, "a.txt=precious")
	}
}

// project builds a small tree below root/src and returns the path of its top.
func project(t *testing.T, root string) string {
	t.Helper()
	top := filepath.Join(root, "src", "proj")
	write(t, filepath.Join(top, "README"), "r")
	write(t, filepath.Join(top, "code", "main.go"), "m")
	write(t, filepath.Join(top, "code", "util", "u.go"), "u")
	mkdir(t, filepath.Join(top, "empty"))
	if runtime.GOOS != "windows" {
		if err := os.Chmod(filepath.Join(top, "code"), 0o750); err != nil {
			t.Fatal(err)
		}
	}
	// Creating the files changed the dates of the directories.
	for _, dir := range []string{"code/util", "code", "empty", ""} {
		if err := os.Chtimes(filepath.Join(top, filepath.FromSlash(dir)), stamp, stamp); err != nil {
			t.Fatal(err)
		}
	}
	return top
}

var projectTree = []string{
	"proj/", "proj/README=r", "proj/code/", "proj/code/main.go=m",
	"proj/code/util/", "proj/code/util/u.go=u", "proj/empty/",
}

func TestCopyTree(t *testing.T) {
	root := t.TempDir()
	top := project(t, root)
	dst := filepath.Join(root, "dst")
	mkdir(t, dst)

	j := &Job{Handler: quiet(t)}
	if err := j.Copy([]string{top}, dst); err != nil {
		t.Fatal(err)
	}
	wantTree(t, dst, projectTree...)
	wantTree(t, filepath.Dir(top), projectTree...)
	if j.Files != 3 || j.Dirs != 4 || j.Bytes != 3 {
		t.Errorf("counted %d files, %d directories, %d bytes; want 3, 4, 3", j.Files, j.Dirs, j.Bytes)
	}

	// A directory gets its date after its files are in, or the date would
	// be that of the copying.
	for _, dir := range []string{"proj", "proj/code", "proj/code/util", "proj/empty"} {
		info, err := os.Stat(filepath.Join(dst, filepath.FromSlash(dir)))
		if err != nil {
			t.Fatal(err)
		}
		if !info.ModTime().Equal(stamp) {
			t.Errorf("%s is dated %v, want %v", dir, info.ModTime(), stamp)
		}
	}
	if keepsModes() {
		info, _ := os.Stat(filepath.Join(dst, "proj", "code"))
		if info.Mode().Perm() != 0o750 {
			t.Errorf("proj/code has permissions %v, want 0750", info.Mode().Perm())
		}
	}
	noLeftovers(t, root)
}

func TestCopyTreeFromAReadOnlyDirectory(t *testing.T) {
	if noPermissions() {
		t.Skip("needs permissions")
	}
	// The copy of a directory that cannot be written must still be filled.
	root := t.TempDir()
	top := project(t, root)
	locked := filepath.Join(top, "code")
	if err := os.Chmod(locked, 0o555); err != nil {
		t.Fatal(err)
	}
	dst := filepath.Join(root, "dst")
	mkdir(t, dst)
	t.Cleanup(func() {
		os.Chmod(locked, 0o755)
		os.Chmod(filepath.Join(dst, "proj", "code"), 0o755)
	})

	if err := (&Job{Handler: quiet(t)}).Copy([]string{top}, dst); err != nil {
		t.Fatal(err)
	}
	wantTree(t, dst, projectTree...)
	if info, _ := os.Stat(filepath.Join(dst, "proj", "code")); info.Mode().Perm() != 0o555 {
		t.Errorf("the copy has permissions %v, want 0555 like the original", info.Mode().Perm())
	}
}

func TestCopyTreeMergesIntoADirectoryThatExists(t *testing.T) {
	root := t.TempDir()
	top := project(t, root)
	dst := filepath.Join(root, "dst")
	write(t, filepath.Join(dst, "proj", "keep.txt"), "k")
	write(t, filepath.Join(dst, "proj", "README"), "old")
	write(t, filepath.Join(dst, "proj", "code", "main.go"), "old")

	if err := os.Chmod(filepath.Join(dst, "proj"), 0o700); err != nil {
		t.Fatal(err)
	}

	h := &fake{t: t, answers: []Answer{Overwrite, Skip}}
	j := &Job{Handler: h}
	if err := j.Copy([]string{top}, dst); err != nil {
		t.Fatal(err)
	}
	h.done()
	wantTree(t, dst,
		"proj/", "proj/README=r", "proj/code/", "proj/code/main.go=old",
		"proj/code/util/", "proj/code/util/u.go=u", "proj/empty/", "proj/keep.txt=k")
	// The directory that was there keeps its own permissions.
	if info, _ := os.Stat(filepath.Join(dst, "proj")); keepsModes() && info.Mode().Perm() != 0o700 {
		t.Errorf("the directory that was merged into now has permissions %v, want 0700 as before", info.Mode().Perm())
	}
	// A tree of which a part was skipped is not done.
	if len(j.Done) != 0 {
		t.Errorf("Done = %v, want nothing: one file was skipped", j.Done)
	}
}

func TestCopyDirectoryIntoItself(t *testing.T) {
	for _, into := range []string{"", "code", filepath.Join("code", "util"), filepath.Join("code", "new", "deeper")} {
		root := t.TempDir()
		top := project(t, root)
		h := &fake{t: t, recovery: []Recovery{SkipThis}}
		j := &Job{Handler: h}
		if err := j.Copy([]string{top}, filepath.Join(top, into)+string(filepath.Separator)); err != nil {
			t.Fatalf("into %q: %v", into, err)
		}
		h.done()
		if len(h.failures) != 1 {
			t.Fatalf("into %q: %d failures, want 1", into, len(h.failures))
		}
		wantFailure(t, h.failures[0], "copy", top, ErrIntoItself)
		if len(j.Done) != 0 {
			t.Errorf("into %q: Done = %v", into, j.Done)
		}
		// Nothing may have been created, not even the directory asked for.
		wantTree(t, filepath.Dir(top), projectTree...)
	}
}

func TestCopyDirectoryIntoItselfThroughALink(t *testing.T) {
	root := t.TempDir()
	top := project(t, root)
	alias := filepath.Join(root, "alias")
	symlink(t, filepath.Join(top, "code"), alias)

	h := &fake{t: t, recovery: []Recovery{SkipThis}}
	if err := (&Job{Handler: h}).Copy([]string{top}, alias); err != nil {
		t.Fatal(err)
	}
	h.done()
	if len(h.failures) != 1 {
		t.Fatalf("%d failures, want 1", len(h.failures))
	}
	wantFailure(t, h.failures[0], "copy", top, ErrIntoItself)
	wantTree(t, filepath.Dir(top), projectTree...)
}

func TestCopyDirectoryOverAFile(t *testing.T) {
	root := t.TempDir()
	top := project(t, root)
	dst := filepath.Join(root, "dst")
	write(t, filepath.Join(dst, "proj"), "a file")

	h := &fake{t: t, recovery: []Recovery{SkipThis}}
	if err := (&Job{Handler: h}).Copy([]string{top}, dst); err != nil {
		t.Fatal(err)
	}
	h.done()
	wantFailure(t, h.failures[0], "create directory", filepath.Join(dst, "proj"), ErrNotDir)
	wantTree(t, dst, "proj=a file")
}

func TestCopyFileOverADirectory(t *testing.T) {
	root := t.TempDir()
	src := filepath.Join(root, "src", "name")
	write(t, src, "a file")
	dst := filepath.Join(root, "dst")
	write(t, filepath.Join(dst, "name", "inside.txt"), "i")

	h := &fake{t: t, recovery: []Recovery{SkipThis}}
	if err := (&Job{Handler: h}).Copy([]string{src}, dst); err != nil {
		t.Fatal(err)
	}
	h.done()
	wantFailure(t, h.failures[0], "copy", src, ErrIsDir)
	wantTree(t, dst, "name/", "name/inside.txt=i")
}

func TestCopyKeepsLinksAsLinks(t *testing.T) {
	root := t.TempDir()
	src, dst := filepath.Join(root, "src"), filepath.Join(root, "dst")
	write(t, filepath.Join(src, "real.txt"), "r")
	symlink(t, "real.txt", filepath.Join(src, "link"))
	symlink(t, "nowhere", filepath.Join(src, "dangling"))
	symlink(t, ".", filepath.Join(src, "loop")) // following this one would never end
	mkdir(t, dst)

	j := &Job{Handler: quiet(t)}
	if err := j.Copy([]string{src}, dst); err != nil {
		t.Fatal(err)
	}
	wantTree(t, dst, "src/", "src/dangling -> nowhere", "src/link -> real.txt", "src/loop -> .", "src/real.txt=r")
	if j.Files != 4 || j.Dirs != 1 {
		t.Errorf("counted %d files and %d directories, want 4 and 1", j.Files, j.Dirs)
	}
	noLeftovers(t, root)
}

func TestCopyLinkOverAFile(t *testing.T) {
	root := t.TempDir()
	src, dst := filepath.Join(root, "src"), filepath.Join(root, "dst")
	symlink(t, "target", filepath.Join(mkdirAll(t, src), "name"))
	write(t, filepath.Join(dst, "name"), "old")

	h := &fake{t: t, answers: []Answer{Overwrite}}
	if err := (&Job{Handler: h}).Copy([]string{filepath.Join(src, "name")}, dst); err != nil {
		t.Fatal(err)
	}
	h.done()
	wantTree(t, dst, "name -> target")
	noLeftovers(t, root)
}

func mkdirAll(t *testing.T, path string) string {
	t.Helper()
	mkdir(t, path)
	return path
}

func TestCopyFileOverALinkReplacesTheLink(t *testing.T) {
	root := t.TempDir()
	src, dst := filepath.Join(root, "src", "name"), filepath.Join(root, "dst")
	write(t, src, "new")
	write(t, filepath.Join(dst, "target"), "the target must stay as it is")
	symlink(t, "target", filepath.Join(dst, "name"))

	h := &fake{t: t, answers: []Answer{Overwrite}}
	if err := (&Job{Handler: h}).Copy([]string{src}, dst); err != nil {
		t.Fatal(err)
	}
	wantTree(t, dst, "name=new", "target=the target must stay as it is")
}

func TestCopyRetry(t *testing.T) {
	if noPermissions() {
		t.Skip("needs a file that cannot be read")
	}
	root := t.TempDir()
	src, dst := filepath.Join(root, "src", "a.txt"), filepath.Join(root, "dst")
	writeMode(t, src, "secret", 0)
	mkdir(t, dst)

	// The user is told, fixes the cause, and asks to try again.
	h := &fake{t: t, recovery: []Recovery{Retry}}
	h.onFail = func(error) { os.Chmod(src, 0o600) }
	j := &Job{Handler: h}
	if err := j.Copy([]string{src}, dst); err != nil {
		t.Fatal(err)
	}
	h.done()
	wantFailure(t, h.failures[0], "copy", src, fs.ErrPermission)
	wantTree(t, dst, "a.txt=secret")
	// The copy is like the file as it is now, not as it was when the job
	// first looked at it.
	if info, _ := os.Stat(filepath.Join(dst, "a.txt")); info.Mode().Perm() != 0o600 {
		t.Errorf("the copy has permissions %v, want 0600", info.Mode().Perm())
	}
	if !reflect.DeepEqual(j.Done, []string{src}) || j.Files != 1 {
		t.Errorf("Done = %v, Files = %d", j.Done, j.Files)
	}
	noLeftovers(t, root)
}

func TestCopyFailures(t *testing.T) {
	if noPermissions() {
		t.Skip("needs files that cannot be read")
	}
	tests := []struct {
		name     string
		recovery []Recovery
		want     []string
		failures int
		stopped  bool
	}{
		{"skip each", []Recovery{SkipThis, SkipThis}, []string{"c.txt=C"}, 2, false},
		{"skip all is asked once", []Recovery{SkipErrors}, []string{"c.txt=C"}, 1, false},
		{"stop", []Recovery{StopJob}, nil, 1, true},
		{"retry, then skip", []Recovery{Retry, Retry, SkipThis, SkipThis}, []string{"c.txt=C"}, 4, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			root := t.TempDir()
			src, dst := filepath.Join(root, "src"), filepath.Join(root, "dst")
			writeMode(t, filepath.Join(src, "a.txt"), "A", 0)
			writeMode(t, filepath.Join(src, "b.txt"), "B", 0)
			write(t, filepath.Join(src, "c.txt"), "C")
			mkdir(t, dst)

			h := &fake{t: t, recovery: tt.recovery}
			j := &Job{Handler: h}
			err := j.Copy([]string{filepath.Join(src, "a.txt"), filepath.Join(src, "b.txt"), filepath.Join(src, "c.txt")}, dst)
			if stopped := errors.Is(err, ErrStopped); stopped != tt.stopped || (err != nil && !stopped) {
				t.Errorf("Copy = %v, want stopped=%v", err, tt.stopped)
			}
			h.done()
			if len(h.failures) != tt.failures {
				t.Errorf("%d failures reported, want %d", len(h.failures), tt.failures)
			}
			wantTree(t, dst, tt.want...)
			noLeftovers(t, root)
		})
	}
}

func TestCopyMissingSource(t *testing.T) {
	root := t.TempDir()
	missing := filepath.Join(root, "missing.txt")
	h := &fake{t: t, recovery: []Recovery{SkipThis}}
	j := &Job{Handler: h}
	if err := j.Copy([]string{missing}, root); err != nil {
		t.Fatal(err)
	}
	h.done()
	wantFailure(t, h.failures[0], "copy", missing, fs.ErrNotExist)
	if len(j.Done) != 0 {
		t.Errorf("Done = %v", j.Done)
	}
}

// A failed copy must not cost the file that was to be replaced.
func TestCopyThatFailsHalfwayKeepsTheOldFile(t *testing.T) {
	root := t.TempDir()
	src, dst := filepath.Join(root, "src", "a.txt"), filepath.Join(root, "dst", "a.txt")
	write(t, src, "0123456789")
	write(t, dst, "the old file")

	h := &fake{t: t, answers: []Answer{Overwrite}, recovery: []Recovery{SkipThis}}
	j := &Job{Handler: h, FS: faultFS{create: fullAfter(4)}}
	if err := j.Copy([]string{src}, filepath.Dir(dst)); err != nil {
		t.Fatal(err)
	}
	h.done()
	wantFailure(t, h.failures[0], "copy", src, errDiskFull)
	wantTree(t, filepath.Dir(dst), "a.txt=the old file")
	if len(j.Done) != 0 || j.Files != 0 || j.Bytes != 0 {
		t.Errorf("Done = %v, Files = %d, Bytes = %d; want nothing counted", j.Done, j.Files, j.Bytes)
	}
	noLeftovers(t, root)
}

func TestCopyStoppedHalfwayKeepsTheOldFile(t *testing.T) {
	root := t.TempDir()
	src, dst := filepath.Join(root, "src", "a.txt"), filepath.Join(root, "dst", "a.txt")
	write(t, src, "0123456789")
	write(t, dst, "the old file")

	// The third time the job looks up, four of the ten bytes are written.
	h := &fake{t: t, answers: []Answer{Overwrite}, stopAt: 3}
	j := &Job{Handler: h, chunk: 4}
	if err := j.Copy([]string{src}, filepath.Dir(dst)); !errors.Is(err, ErrStopped) {
		t.Fatalf("Copy = %v, want ErrStopped", err)
	}
	if !reflect.DeepEqual(h.progress, [][2]int64{{4, 10}}) {
		t.Errorf("progress = %v, want the job to stop after one piece", h.progress)
	}
	wantTree(t, filepath.Dir(dst), "a.txt=the old file")
	noLeftovers(t, root)
}

func TestCopyStoppedBeforeItStarts(t *testing.T) {
	root := t.TempDir()
	src := filepath.Join(root, "src", "a.txt")
	write(t, src, "A")
	dst := mkdirAll(t, filepath.Join(root, "dst"))

	h := &fake{t: t, stopAt: 1}
	j := &Job{Handler: h}
	if err := j.Copy([]string{src}, dst); !errors.Is(err, ErrStopped) {
		t.Fatalf("Copy = %v, want ErrStopped", err)
	}
	wantTree(t, dst)
}

func TestCopyReportsProgress(t *testing.T) {
	root := t.TempDir()
	src := filepath.Join(root, "a.txt")
	write(t, src, "0123456789")

	h := quiet(t)
	j := &Job{Handler: h, chunk: 4}
	if err := j.Copy([]string{src}, filepath.Join(root, "b.txt")); err != nil {
		t.Fatal(err)
	}
	if want := [][2]int64{{4, 10}, {8, 10}, {10, 10}}; !reflect.DeepEqual(h.progress, want) {
		t.Errorf("progress = %v, want %v", h.progress, want)
	}
	if j.Bytes != 10 {
		t.Errorf("Bytes = %d", j.Bytes)
	}
}

func TestCopyBigFile(t *testing.T) {
	root := t.TempDir()
	data := make([]byte, 3<<20+17) // more than one piece, and not a round number
	r := rand.New(rand.NewPCG(7, 11))
	for i := range data {
		data[i] = byte(r.Uint32())
	}
	src := filepath.Join(root, "big.bin")
	if err := os.WriteFile(src, data, 0o644); err != nil {
		t.Fatal(err)
	}

	h := quiet(t)
	j := &Job{Handler: h}
	if err := j.Copy([]string{src}, filepath.Join(root, "copy.bin")); err != nil {
		t.Fatal(err)
	}
	got, err := os.ReadFile(filepath.Join(root, "copy.bin"))
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(got, data) {
		t.Errorf("the copy differs from the original")
	}
	if n := len(h.progress); n < 3 || h.progress[n-1] != [2]int64{int64(len(data)), int64(len(data))} {
		t.Errorf("progress was reported %d times, last %v", n, h.progress[max(n-1, 0):])
	}
	noLeftovers(t, root)
}

func TestCopyEmptyFile(t *testing.T) {
	root := t.TempDir()
	src := filepath.Join(root, "empty")
	write(t, src, "")
	j := &Job{Handler: quiet(t)}
	if err := j.Copy([]string{src}, filepath.Join(root, "copy")); err != nil {
		t.Fatal(err)
	}
	wantTree(t, root, "copy=", "empty=")
	if j.Files != 1 {
		t.Errorf("Files = %d", j.Files)
	}
}

func TestCopyReadOnlyFile(t *testing.T) {
	root := t.TempDir()
	src, dst := filepath.Join(root, "src", "a.txt"), filepath.Join(root, "dst")
	writeMode(t, src, "one", 0o444)
	mkdir(t, dst)
	// What "read-only" looks like is for the file system to say: not every
	// one keeps all the permissions.
	original, err := os.Stat(src)
	if err != nil {
		t.Fatal(err)
	}

	if err := (&Job{Handler: quiet(t)}).Copy([]string{src}, dst); err != nil {
		t.Fatal(err)
	}
	if info, _ := os.Stat(filepath.Join(dst, "a.txt")); info.Mode().Perm() != original.Mode().Perm() {
		t.Errorf("the copy has permissions %v, want %v like the original", info.Mode().Perm(), original.Mode().Perm())
	}

	// A read-only file can be replaced: what counts is the directory.
	os.Chmod(src, 0o644)
	if err := os.WriteFile(src, []byte("two"), 0o644); err != nil {
		t.Fatal(err)
	}
	h := &fake{t: t, answers: []Answer{Overwrite}}
	if err := (&Job{Handler: h}).Copy([]string{src}, dst); err != nil {
		t.Fatal(err)
	}
	wantTree(t, dst, "a.txt=two")
}

// special is a file's details with another type.
type special struct {
	fs.FileInfo
	mode fs.FileMode
}

func (s special) Mode() fs.FileMode { return s.mode }
func (s special) IsDir() bool       { return s.mode.IsDir() }

func TestCopySpecialFile(t *testing.T) {
	root := t.TempDir()
	src := filepath.Join(root, "src", "pipe")
	write(t, src, "x")
	write(t, filepath.Join(root, "src", "a.txt"), "A")
	dst := mkdirAll(t, filepath.Join(root, "dst"))

	fsys := faultFS{lstat: func(name string) (fs.FileInfo, error) {
		info, err := os.Lstat(name)
		if err == nil && name == src {
			return special{info, fs.ModeNamedPipe | 0o644}, nil
		}
		return info, err
	}}
	h := &fake{t: t, recovery: []Recovery{SkipThis}}
	j := &Job{Handler: h, FS: fsys}
	if err := j.Copy([]string{filepath.Join(root, "src")}, dst); err != nil {
		t.Fatal(err)
	}
	h.done()
	wantFailure(t, h.failures[0], "copy", src, ErrSpecial)
	wantTree(t, dst, "src/", "src/a.txt=A")
}

func TestCopyNothing(t *testing.T) {
	h := quiet(t)
	if err := (&Job{Handler: h}).Copy(nil, t.TempDir()); err != nil {
		t.Errorf("Copy of nothing = %v", err)
	}
	if len(h.work) != 0 {
		t.Errorf("work reported: %v", h.work)
	}
}

func TestErrorText(t *testing.T) {
	tests := []struct {
		err  error
		want string
	}{
		// The path is said once, not again inside the reason.
		{&Error{"copy", "/a/b", &fs.PathError{Op: "open", Path: "/a/b", Err: fs.ErrPermission}},
			`cannot copy "/a/b": permission denied`},
		{&Error{"move", "/a/b", &os.LinkError{Op: "rename", Old: "/a/b", New: "/c", Err: errOtherDevice}},
			`cannot move "/a/b": invalid cross-device link`},
		{&Error{"copy", "/a/b", ErrSameFile},
			`cannot copy "/a/b": source and destination are the same file`},
		{&Error{"delete", "/a/b", &os.SyscallError{Syscall: "unlink", Err: fs.ErrNotExist}},
			`cannot delete "/a/b": file does not exist`},
	}
	for _, tt := range tests {
		if got := tt.err.Error(); got != tt.want {
			t.Errorf("Error() = %q, want %q", got, tt.want)
		}
	}
	if Copying.String() != "copy" || Moving.String() != "move" || Deleting.String() != "delete" {
		t.Errorf("operation names: %q %q %q", Copying, Moving, Deleting)
	}
}
