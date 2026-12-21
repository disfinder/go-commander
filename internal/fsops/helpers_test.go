// Part of go-commander.
// SPDX-License-Identifier: GPL-3.0-or-later

package fsops

import (
	"errors"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"
)

// stamp is the modification time of every file a test creates.
var stamp = time.Date(2025, time.June, 1, 12, 30, 0, 0, time.Local)

// fake answers the questions of a job from a script and records what it was
// told and asked. A question the script has no answer for fails the test.
type fake struct {
	t        *testing.T
	answers  []Answer        // to conflicts, in order
	recovery []Recovery      // to failures, in order
	onFail   func(err error) // runs when a failure is reported
	stopAt   int             // Interrupted says yes from this call on; 0 is never

	polls     int
	conflicts []Conflict
	failures  []error
	work      []string
	progress  [][2]int64
}

func (f *fake) Working(op Op, from, to string) {
	line := op.String() + " " + from
	if to != "" {
		line += " -> " + to
	}
	f.work = append(f.work, line)
}

func (f *fake) Progress(done, total int64) { f.progress = append(f.progress, [2]int64{done, total}) }

func (f *fake) Conflict(c Conflict) Answer {
	f.conflicts = append(f.conflicts, c)
	if len(f.answers) == 0 {
		f.t.Errorf("unexpected question about %s", c.Dest)
		return Stop
	}
	a := f.answers[0]
	f.answers = f.answers[1:]
	return a
}

func (f *fake) Failed(err error) Recovery {
	f.failures = append(f.failures, err)
	if f.onFail != nil {
		f.onFail(err)
	}
	if len(f.recovery) == 0 {
		f.t.Errorf("unexpected failure: %v", err)
		return StopJob
	}
	r := f.recovery[0]
	f.recovery = f.recovery[1:]
	return r
}

func (f *fake) Interrupted() bool {
	f.polls++
	return f.stopAt > 0 && f.polls >= f.stopAt
}

// quiet returns a handler that expects no question at all.
func quiet(t *testing.T) *fake { return &fake{t: t} }

// done checks that the script was used up.
func (f *fake) done() {
	f.t.Helper()
	if len(f.answers) != 0 || len(f.recovery) != 0 {
		f.t.Errorf("the job did not ask everything the test expected: %d answers and %d recoveries are left",
			len(f.answers), len(f.recovery))
	}
}

// write creates a file with the given content, and its directory if needed.
func write(t *testing.T, path, content string) {
	t.Helper()
	writeMode(t, path, content, 0o644)
}

func writeMode(t *testing.T, path, content string, mode fs.FileMode) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(path, mode); err != nil {
		t.Fatal(err)
	}
	if err := os.Chtimes(path, stamp, stamp); err != nil {
		t.Fatal(err)
	}
}

func mkdir(t *testing.T, path string) {
	t.Helper()
	if err := os.MkdirAll(path, 0o755); err != nil {
		t.Fatal(err)
	}
}

func symlink(t *testing.T, target, name string) {
	t.Helper()
	if err := os.Symlink(target, name); err != nil {
		t.Skipf("symbolic links are not available: %v", err)
	}
}

func read(t *testing.T, path string) string {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

func exists(path string) bool {
	_, err := os.Lstat(path)
	return err == nil
}

// snapshot lists everything below root, one line per file:
//
//	dir/           a directory
//	dir/file=text  a file and its content
//	link -> target a symbolic link
func snapshot(t *testing.T, root string) []string {
	t.Helper()
	out := []string{}
	err := filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, _ := filepath.Rel(root, path)
		if rel == "." {
			return nil
		}
		rel = filepath.ToSlash(rel)
		switch {
		case d.Type()&fs.ModeSymlink != 0:
			target, _ := os.Readlink(path)
			out = append(out, rel+" -> "+target)
		case d.IsDir():
			out = append(out, rel+"/")
		default:
			data, err := os.ReadFile(path)
			if err != nil {
				return err
			}
			out = append(out, rel+"="+string(data))
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	return out
}

func wantTree(t *testing.T, root string, want ...string) {
	t.Helper()
	if want == nil {
		want = []string{}
	}
	if got := snapshot(t, root); !reflect.DeepEqual(got, want) {
		t.Errorf("%s holds\n  %s\nwant\n  %s", filepath.Base(root), strings.Join(got, "\n  "), strings.Join(want, "\n  "))
	}
}

// noLeftovers checks that no temporary file of a job is left below root.
func noLeftovers(t *testing.T, root string) {
	t.Helper()
	err := filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if err == nil && strings.Contains(d.Name(), ".gocmd-") {
			t.Errorf("a temporary file was left behind: %s", path)
		}
		return nil // what cannot be read cannot hide a temporary file of ours
	})
	if err != nil {
		t.Fatal(err)
	}
}

// forgetfulMode reports whether every job runs on a file system whose file
// numbers cannot be trusted (see forgetful, which exists on some systems
// only).
var forgetfulMode = func() bool { return false }

// asListed returns the paths as targets for Delete, each as what it is now:
// the list the user looked at was up to date.
func asListed(paths ...string) []Target {
	var out []Target
	for _, path := range paths {
		info, err := os.Lstat(path)
		out = append(out, Target{Path: path, Dir: err == nil && info.IsDir()})
	}
	return out
}

// wantFailure checks one reported failure: what could not be done, to which
// path, and why.
func wantFailure(t *testing.T, err error, verb, path string, reason error) {
	t.Helper()
	var e *Error
	if !errors.As(err, &e) {
		t.Fatalf("failure %v (%T) is not an *Error", err, err)
	}
	if e.Verb != verb || e.Path != path {
		t.Errorf("failure is about %s %q, want %s %q", e.Verb, e.Path, verb, path)
	}
	if reason != nil && !errors.Is(err, reason) {
		t.Errorf("failure %q does not wrap %q", err, reason)
	}
}

// faultFS is the real file system with some calls replaced, to make things
// fail that a test cannot make fail for real.
type faultFS struct {
	OS
	lstat  func(name string) (fs.FileInfo, error)
	create func(name string, perm fs.FileMode) (io.WriteCloser, error)
	rename func(oldname, newname string) error
	remove func(name string) error
}

func (f faultFS) Lstat(name string) (fs.FileInfo, error) {
	if f.lstat != nil {
		return f.lstat(name)
	}
	return f.OS.Lstat(name)
}

func (f faultFS) Create(name string, perm fs.FileMode) (io.WriteCloser, error) {
	if f.create != nil {
		return f.create(name, perm)
	}
	return f.OS.Create(name, perm)
}

func (f faultFS) Rename(oldname, newname string) error {
	if f.rename != nil {
		return f.rename(oldname, newname)
	}
	return f.OS.Rename(oldname, newname)
}

func (f faultFS) Remove(name string) error {
	if f.remove != nil {
		return f.remove(name)
	}
	return f.OS.Remove(name)
}

var errOtherDevice = errors.New("invalid cross-device link")

// twoDisks returns a Rename that behaves as if the directory disk were a
// file system of its own: nothing can be renamed into it or out of it.
func twoDisks(disk string) func(oldname, newname string) error {
	on := func(path string) bool {
		return path == disk || strings.HasPrefix(path, disk+string(filepath.Separator))
	}
	return func(oldname, newname string) error {
		if on(oldname) != on(newname) {
			return &os.LinkError{Op: "rename", Old: oldname, New: newname, Err: errOtherDevice}
		}
		return os.Rename(oldname, newname)
	}
}

// fullAfter returns a Create whose files accept only a number of bytes, like
// a disk that fills up.
func fullAfter(limit int) func(name string, perm fs.FileMode) (io.WriteCloser, error) {
	return func(name string, perm fs.FileMode) (io.WriteCloser, error) {
		f, err := OS{}.Create(name, perm)
		if err != nil {
			return nil, err
		}
		return &limitedWriter{WriteCloser: f, left: limit}, nil
	}
}

var errDiskFull = errors.New("no space left on device")

type limitedWriter struct {
	io.WriteCloser
	left int
}

func (w *limitedWriter) Write(p []byte) (int, error) {
	if len(p) > w.left {
		n, _ := w.WriteCloser.Write(p[:w.left])
		w.left -= n
		return n, errDiskFull
	}
	n, err := w.WriteCloser.Write(p)
	w.left -= n
	return n, err
}
