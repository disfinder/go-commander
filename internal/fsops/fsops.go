// Part of go-commander.
// SPDX-License-Identifier: GPL-3.0-or-later

// Package fsops copies, moves and deletes files and directory trees.
//
// A Job does the work and talks to its Handler about it: it says what it is
// working on, asks what to do when a file is in the way or something fails,
// and looks up regularly to see whether the user wants it to stop.
//
// How files are treated:
//
//   - A file is copied into a temporary file next to its destination, and
//     that file then takes the destination's name in one step. So a copy
//     that fails or is stopped half-way never costs the file it was going to
//     replace, and never leaves half a file under the final name.
//   - A copy keeps the permissions and the modification time of the
//     original as far as the file system allows. Owners, extended
//     attributes and hard links are not kept, and a file with holes in it
//     (a sparse file) is written out in full.
//   - A symbolic link is copied as a link. It is never followed: not in the
//     source, and not in the destination, where a link with the name of a
//     directory that is being copied is in the way like a file would be.
//   - What a job has put in place it never replaces. If two of its sources
//     come to the same name (which happens when a file system ignores
//     capitals), the second is reported and left where it was.
//   - A move is a rename where that works, and a copy followed by a delete
//     where it does not (to another disk).
//   - Deleting a directory deletes everything in it. A link to a directory
//     is deleted as a link; what it points to is not touched.
package fsops

import (
	"errors"
	"fmt"
	"io"
	"io/fs"
	"math/rand/v2"
	"os"
	"path/filepath"
	"runtime"
	"strings"
)

// Op is what a job does to an item.
type Op int

// Operations.
const (
	Copying Op = iota
	Moving
	Deleting
)

// String returns the verb of an operation: "copy", "move" or "delete".
func (op Op) String() string {
	switch op {
	case Copying:
		return "copy"
	case Moving:
		return "move"
	case Deleting:
		return "delete"
	}
	return "?"
}

// Answer is what to do about a file that is in the way.
type Answer int

// Answers to a Conflict.
const (
	Overwrite    Answer = iota // replace the file
	OverwriteAll               // replace it, and all later ones without asking
	Skip                       // leave the file and go on
	SkipAll                    // leave it, and all later ones without asking
	Stop                       // end the job
)

// Recovery is what to do about a failure.
type Recovery int

// Recoveries from a failure.
const (
	Retry      Recovery = iota // try the same step again
	SkipThis                   // leave this item and go on
	SkipErrors                 // leave it, and all later failures without asking
	StopJob                    // end the job
)

// Conflict describes a file that is in the way of a copy or a move.
type Conflict struct {
	Source, Dest         string
	SourceInfo, DestInfo fs.FileInfo
}

// Handler is the other side of a job: usually the user interface.
type Handler interface {
	// Working says which item the job turns to. to is empty when the item
	// has no destination.
	Working(op Op, from, to string)
	// Progress says how many bytes of the current file are written. total
	// is the size the file had when the copy began.
	Progress(done, total int64)
	// Conflict asks what to do about a file that is in the way.
	Conflict(c Conflict) Answer
	// Failed reports a failure, as an *Error, and asks how to go on.
	Failed(err error) Recovery
	// Interrupted says whether the job should stop. It is called often.
	Interrupted() bool
}

// Error is a failure of one step of a job.
type Error struct {
	Verb string // what could not be done: "copy", "move", "delete", "create directory"
	Path string // to what
	Err  error  // why
}

// Error returns a text such as: cannot copy "/a/b": permission denied.
func (e *Error) Error() string {
	return fmt.Sprintf("cannot %s \"%s\": %s", e.Verb, e.Path, Reason(e.Err))
}

// Unwrap returns the cause.
func (e *Error) Unwrap() error { return e.Err }

// Reason returns the text of an error without the operation and the path
// that the os package puts in front of it: "permission denied" instead of
// "open /a/b: permission denied".
func Reason(err error) string {
	var (
		pathErr *fs.PathError
		linkErr *os.LinkError
		sysErr  *os.SyscallError
	)
	switch {
	case errors.As(err, &pathErr):
		return pathErr.Err.Error()
	case errors.As(err, &linkErr):
		return linkErr.Err.Error()
	case errors.As(err, &sysErr):
		return sysErr.Err.Error()
	}
	return err.Error()
}

// Errors of a job.
var (
	// ErrStopped is returned by a job that the user stopped.
	ErrStopped = errors.New("stopped")

	// The following are reported to the Handler, inside an *Error.
	ErrSameFile    = errors.New("source and destination are the same file")
	ErrIntoItself  = errors.New("a directory cannot be put into itself")
	ErrIsDir       = errors.New("a directory with that name is in the way")
	ErrNotDir      = errors.New("a file with that name is in the way")
	ErrSpecial     = errors.New("neither a file nor a directory nor a link")
	ErrCollision   = errors.New("another file of this job has taken that name")
	ErrUnsafeName  = errors.New("this system cannot tell a name that ends in a dot or a blank from the name without it")
	ErrBecameDir   = errors.New("it has become a directory since the list was read")
	ErrNoLongerDir = errors.New("it is no longer the directory it was when the list was read")
)

// errSkipped says that an item was left out and the job goes on.
var errSkipped = errors.New("skipped")

// Job copies, moves or deletes. Its exported fields may be read when it is
// done.
type Job struct {
	FS      FS      // nil means the real file system
	Handler Handler // required

	Files int      // files and links copied, moved or deleted
	Dirs  int      // directories copied, moved or deleted
	Bytes int64    // bytes written
	Done  []string // the sources that were dealt with completely

	overwriteAll bool // the answer to all further conflicts is yes
	skipAll      bool // the answer to all further conflicts is no
	skipErrors   bool // all further failures are skipped

	own ownSet // what the job has put at the destination

	chunk int64 // bytes written between two looks at the Handler; 0 is the default

	dropsEndings bool // the system drops a dot or blank at the end of a name
}

// unsafeName reports whether a name is one that Windows cannot reach by the
// usual means: there the system drops a dot or a blank at the end of a name
// before it looks for the file, and so finds the neighbour whose name has no
// such ending, or nothing. Deleting "report." would delete "report".
func unsafeName(name string) bool {
	if name == "." || name == ".." {
		return false
	}
	return strings.HasSuffix(name, ".") || strings.HasSuffix(name, " ")
}

// Reachable returns nil if the system acts on the very file that path names,
// and ErrUnsafeName if it would act on another: on Windows, for a name that
// ends in a dot or a blank.
func Reachable(path string) error {
	if runtime.GOOS == "windows" && unsafeName(filepath.Base(path)) {
		return ErrUnsafeName
	}
	return nil
}

// reachable checks that the file at path is the one the system will act on.
func (j *Job) reachable(path string) error {
	if j.dropsEndings && unsafeName(filepath.Base(path)) {
		return ErrUnsafeName
	}
	return nil
}

// defaultChunk is how much is written before the job reports progress and
// looks whether it should stop.
const defaultChunk = 1 << 20

// Copy copies the sources to dest. If dest is a directory, ends in a path
// separator, or there are several sources, the sources are put into dest
// under their own names; otherwise dest is the name of the copy. Directories
// that are missing on the way to the destination are created.
//
// The result is nil when the job ran to its end, even if items were skipped,
// and ErrStopped when the user ended it.
func (j *Job) Copy(sources []string, dest string) error {
	return j.transfer(Copying, sources, dest)
}

// Move moves the sources to dest, which is read as for Copy. Moving one file
// to a name in its own directory renames it.
func (j *Job) Move(sources []string, dest string) error {
	return j.transfer(Moving, sources, dest)
}

// Target is something to delete: a path, and what the user saw there when
// agreeing to its deletion.
type Target struct {
	Path string
	Dir  bool // a directory, not a link to one: deleted with everything in it
}

// Delete deletes the targets, directories with everything in them.
//
// Time passes between the user's look at a list and the deletion, and what
// has a name can change meanwhile. Whoever agreed to delete a file has not
// agreed to delete a tree. So a target is deleted only if it still is what
// it was, a directory or not; otherwise it is reported as a failure, with
// ErrBecameDir or ErrNoLongerDir, and left alone.
func (j *Job) Delete(targets []Target) error {
	j.init()
	for _, target := range targets {
		switch err := j.remove(target.Path, &target); {
		case err == nil:
			j.Done = append(j.Done, target.Path)
		case err != errSkipped:
			return err
		}
	}
	return nil
}

// quirk, if it is not nil, is put around the file system of every job. It is
// nil except in tests, which use it to run all jobs on a file system that
// behaves in some odd way.
var quirk func(FS) FS

func (j *Job) init() {
	if j.FS == nil {
		j.FS = OS{}
	}
	if quirk != nil {
		j.FS = quirk(j.FS)
	}
	if runtime.GOOS == "windows" {
		j.dropsEndings = true
	}
}

// attempt runs a step until it succeeds or the user gives up on it. It
// returns nil, errSkipped or ErrStopped.
func (j *Job) attempt(verb, path string, step func() error) error {
	for {
		err := step()
		if err == nil || err == ErrStopped || err == errSkipped {
			return err
		}
		if j.skipErrors {
			return errSkipped
		}
		switch j.Handler.Failed(&Error{Verb: verb, Path: path, Err: err}) {
		case Retry:
		case SkipThis:
			return errSkipped
		case SkipErrors:
			j.skipErrors = true
			return errSkipped
		default:
			return ErrStopped
		}
	}
}

// enter starts work on an item: it looks whether to stop, announces the item
// and examines it.
func (j *Job) enter(op Op, src, dst string) (fs.FileInfo, error) {
	if j.Handler.Interrupted() {
		return nil, ErrStopped
	}
	j.Handler.Working(op, src, dst)
	var info fs.FileInfo
	err := j.attempt(op.String(), src, func() (err error) {
		if err := j.reachable(src); err != nil {
			return err
		}
		info, err = j.FS.Lstat(src)
		return err
	})
	return info, err
}

func (j *Job) transfer(op Op, sources []string, dest string) error {
	j.init()
	if len(sources) == 0 {
		return nil
	}
	into := len(sources) > 1 || endsInSeparator(dest) ||
		(j.isDir(dest) && !j.sameButForCase(sources[0], dest))
	for _, src := range sources {
		dst := dest
		if into {
			dst = filepath.Join(dest, filepath.Base(src))
		}
		switch err := j.top(op, src, dst); {
		case err == nil:
			j.Done = append(j.Done, src)
		case err != errSkipped:
			return err
		}
	}
	return nil
}

func endsInSeparator(path string) bool {
	return path != "" && os.IsPathSeparator(path[len(path)-1])
}

func (j *Job) isDir(path string) bool {
	info, err := j.FS.Stat(path)
	return err == nil && info.IsDir()
}

// sameButForCase reports whether dst is another spelling of the name of src
// that differs only in capitals. On a file system that does not tell
// capitals from small letters, moving "readme" to "README" would otherwise
// look like moving a file onto itself.
func (j *Job) sameButForCase(src, dst string) bool {
	src, dst = filepath.Clean(src), filepath.Clean(dst)
	if src == dst || filepath.Dir(src) != filepath.Dir(dst) ||
		!strings.EqualFold(filepath.Base(src), filepath.Base(dst)) {
		return false
	}
	a, errA := j.FS.Lstat(src)
	b, errB := j.FS.Lstat(dst)
	return errA == nil && errB == nil && j.FS.SameFile(a, b)
}

// respell gives a file the name dst, which is another spelling of its name
// src: to the file system both are names of this one file.
//
// Renaming does that, on most systems. Linux does nothing when a file on a
// FAT volume is renamed to another spelling of its name, and reports that
// as done: a file renamed to itself needs no work. So the directory is asked
// afterwards which spelling it holds, and if it is not the new one, the file
// goes there by way of a third name.
func (j *Job) respell(src, dst string) error {
	if err := j.FS.Rename(src, dst); err != nil {
		return err
	}
	if j.spelled(dst) {
		return nil
	}
	// Should the program be killed between the two steps, the file is left
	// under the third name. So that is one the user can find: not hidden,
	// and next to the old one.
	third := src + tempName()
	err := j.FS.Rename(src, third)
	if err != nil {
		// The name may be too long to have anything added to it.
		third = filepath.Join(filepath.Dir(src), tempName())
		err = j.FS.Rename(src, third)
	}
	if err != nil {
		return err
	}
	if err := j.FS.Rename(third, dst); err != nil {
		j.FS.Rename(third, src) // back to the name it had
		return err
	}
	return nil
}

// spelled reports whether the directory lists the last element of path as
// it is written here. If the directory cannot be read, the answer is yes:
// there is no reason to think otherwise.
func (j *Job) spelled(path string) bool {
	entries, err := j.FS.ReadDir(filepath.Dir(path))
	if err != nil {
		return true
	}
	for _, e := range entries {
		if e.Name() == filepath.Base(path) {
			return true
		}
	}
	return false
}

// top copies or moves one of the sources the job was given.
func (j *Job) top(op Op, src, dst string) error {
	info, err := j.enter(op, src, dst)
	if err != nil {
		return err
	}

	if op == Moving && j.sameButForCase(src, dst) {
		err := j.attempt(op.String(), src, func() error { return j.respell(src, dst) })
		if err == nil {
			j.count(info)
			j.keep(dst)
		}
		return err
	}

	if info.IsDir() {
		// Before anything is created: a directory that is copied into
		// itself would be copied without end.
		if err := j.attempt(op.String(), src, func() error { return j.place(dst, info) }); err != nil {
			return err
		}
	}
	parent := filepath.Dir(dst)
	if err := j.attempt("create directory", parent, func() error { return j.FS.MkdirAll(parent, 0o777) }); err != nil {
		return err
	}
	return j.item(op, src, dst, info)
}

func (j *Job) count(info fs.FileInfo) {
	if info.IsDir() {
		j.Dirs++
	} else {
		j.Files++
	}
}

// keep remembers that the job has put the file or directory at path in place.
func (j *Job) keep(path string) {
	if info, err := j.FS.Lstat(path); err == nil {
		j.own.add(path, info)
	}
}

// inOwnDir reports whether path lies in a directory that the job has put in
// place. Everything in such a directory came with the job.
func (j *Job) inOwnDir(path string) bool {
	if j.own.empty() {
		return false
	}
	for dir := filepath.Dir(path); ; {
		if info, err := j.FS.Lstat(dir); err == nil && info.IsDir() && j.own.has(j.FS, dir, info) {
			return true
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			return false
		}
		dir = parent
	}
}

// place checks that the directory described by info is not about to be put
// onto itself or into itself.
func (j *Job) place(dst string, info fs.FileInfo) error {
	if existing, err := j.FS.Stat(dst); err == nil && j.FS.SameFile(existing, info) {
		return ErrSameFile
	}
	// Where dst will really be: the part of its path that exists already,
	// with the links in it resolved. The directories above that place are
	// the ones the copy would be inside of.
	dir := dst
	if abs, err := filepath.Abs(dst); err == nil {
		dir = abs
	}
	for {
		if _, err := j.FS.Stat(dir); err == nil {
			break
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			break
		}
		dir = parent
	}
	if resolved, err := j.FS.EvalSymlinks(dir); err == nil {
		dir = resolved
	}
	for {
		if above, err := j.FS.Stat(dir); err == nil && j.FS.SameFile(above, info) {
			return ErrIntoItself
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			return nil
		}
		dir = parent
	}
}

// item copies or moves one item, which enter has examined.
func (j *Job) item(op Op, src, dst string, info fs.FileInfo) error {
	switch {
	case info.IsDir():
		return j.dir(op, src, dst, info)
	case op == Moving:
		return j.moveFile(src, dst, info)
	}
	if err := j.clear(op, src, dst, info); err != nil {
		return err
	}
	return j.attempt(op.String(), src, func() error { return j.duplicate(src, dst, info) })
}

// clear makes sure that dst may be written: either nothing is there, or the
// user agrees to replace what is.
func (j *Job) clear(op Op, src, dst string, info fs.FileInfo) error {
	var existing fs.FileInfo
	err := j.attempt(op.String(), src, func() error {
		var err error
		existing, err = j.FS.Lstat(dst)
		switch {
		case errors.Is(err, fs.ErrNotExist):
			existing = nil
			return nil
		case err != nil:
			return err
		case j.FS.SameFile(info, existing):
			return ErrSameFile
		case info.Mode()&fs.ModeSymlink != 0 && j.leadsTo(src, existing):
			// A link put in the place of the file it points to would point
			// to itself, and the file would be gone.
			return ErrSameFile
		case existing.IsDir():
			return ErrIsDir
		case j.own.has(j.FS, dst, existing) || j.inOwnDir(dst):
			// Not a question for the user: by now this may be the only
			// copy of what was put there.
			return ErrCollision
		}
		return nil
	})
	if err != nil || existing == nil {
		return err
	}

	switch {
	case j.overwriteAll:
		return nil
	case j.skipAll:
		return errSkipped
	}
	switch j.Handler.Conflict(Conflict{Source: src, Dest: dst, SourceInfo: info, DestInfo: existing}) {
	case Overwrite:
		return nil
	case OverwriteAll:
		j.overwriteAll = true
		return nil
	case Skip:
		return errSkipped
	case SkipAll:
		j.skipAll = true
		return errSkipped
	}
	return ErrStopped
}

// leadsTo reports whether the link at path points, in the end, to the file
// whose details are target.
func (j *Job) leadsTo(path string, target fs.FileInfo) bool {
	end, err := j.FS.Stat(path)
	return err == nil && j.FS.SameFile(end, target)
}

// put gives the file at from the name to, in the place of whatever has that
// name now. That something is there, and that it may go, has been settled
// before (see clear).
//
// Renaming does that in one step, where the system lets it. Windows does not
// rename onto a link to a directory, nor onto a file that is read-only, and
// calls it a lack of permission. Then way is made first: the link is
// removed, or the file is made writable. That takes two steps instead of
// one, so it is done only when the one step has been refused.
func (j *Job) put(from, to string) error {
	err := j.FS.Rename(from, to)
	if err == nil || !errors.Is(err, fs.ErrPermission) {
		return err
	}
	inWay, statErr := j.FS.Lstat(to)
	switch {
	case statErr != nil:
		return err
	case inWay.Mode()&fs.ModeSymlink != 0:
		if j.FS.Remove(to) != nil {
			return err
		}
	case inWay.Mode().IsRegular() && inWay.Mode().Perm()&0o200 == 0:
		if j.FS.Chmod(to, inWay.Mode().Perm()|0o200) != nil {
			return err
		}
	default:
		return err
	}
	return j.FS.Rename(from, to)
}

// duplicate makes dst a copy of src, which is not a directory. Whatever has
// the name dst is replaced.
func (j *Job) duplicate(src, dst string, info fs.FileInfo) error {
	switch {
	case info.Mode()&fs.ModeSymlink != 0:
		return j.writeLink(src, dst)
	case info.Mode().IsRegular():
		return j.writeFile(src, dst, info)
	}
	return ErrSpecial
}

// tempName returns a name for a file that will take its real name once it
// is complete.
func tempName() string { return fmt.Sprintf(".gocmd-%08x.tmp", rand.Uint32()) }

func (j *Job) writeFile(src, dst string, info fs.FileInfo) (err error) {
	in, err := j.FS.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()

	// The file as it is now, which need not be how it was when the job
	// first looked: a failure may have been repaired in between.
	if file, ok := in.(interface{ Stat() (fs.FileInfo, error) }); ok {
		if now, err := file.Stat(); err == nil {
			info = now
		}
	}

	var (
		tmp string
		out io.WriteCloser
	)
	for range 16 { // until a name is found that is free
		tmp = filepath.Join(filepath.Dir(dst), tempName())
		if out, err = j.FS.Create(tmp, 0o600); !errors.Is(err, fs.ErrExist) {
			break
		}
	}
	if err != nil {
		return err
	}
	open := true
	defer func() {
		if err != nil {
			if open {
				out.Close()
			}
			j.FS.Remove(tmp)
		}
	}()

	chunk := j.chunk
	if chunk <= 0 {
		chunk = defaultChunk
	}
	var done int64
	for {
		if j.Handler.Interrupted() {
			return ErrStopped
		}
		n, err := io.CopyN(out, in, chunk)
		done += n
		if n > 0 {
			j.Handler.Progress(done, info.Size())
		}
		if err == io.EOF {
			break
		}
		if err != nil {
			return err
		}
	}
	open = false
	if err := out.Close(); err != nil {
		return err
	}

	// Best effort: not every file system has permissions and times.
	j.FS.Chmod(tmp, info.Mode().Perm())
	j.FS.Chtimes(tmp, info.ModTime())

	if err := j.put(tmp, dst); err != nil {
		return err
	}
	j.keep(dst)
	j.Files++
	j.Bytes += done
	return nil
}

func (j *Job) writeLink(src, dst string) error {
	target, err := j.FS.Readlink(src)
	if err != nil {
		return err
	}
	tmp := filepath.Join(filepath.Dir(dst), tempName())
	if err := j.FS.Symlink(target, tmp); err != nil {
		return err
	}
	if err := j.put(tmp, dst); err != nil {
		j.FS.Remove(tmp)
		return err
	}
	j.keep(dst)
	j.Files++
	return nil
}

// worthCopying reports whether a failed rename may be made good by copying
// and deleting. That is how files get to another disk, and the error for
// that case has no name that all systems share. So everything is worth a
// try except what copying would not get past either.
func worthCopying(err error) bool {
	return !errors.Is(err, fs.ErrPermission) && !errors.Is(err, fs.ErrNotExist)
}

func (j *Job) moveFile(src, dst string, info fs.FileInfo) error {
	if err := j.clear(Moving, src, dst, info); err != nil {
		return err
	}
	copied := false
	err := j.attempt("move", src, func() error {
		err := j.put(src, dst)
		if err == nil || !worthCopying(err) {
			return err
		}
		if err := j.duplicate(src, dst, info); err != nil {
			return err
		}
		copied = true
		return nil
	})
	if err != nil {
		return err
	}
	if !copied {
		j.keep(dst)
		j.Files++
		return nil
	}
	return j.attempt("delete", src, func() error { return j.FS.Remove(src) })
}

// dir copies or moves a directory.
func (j *Job) dir(op Op, src, dst string, info fs.FileInfo) error {
	// A directory that the job itself has made is not a source: the job
	// would be copying its own output, and that has no end.
	err := j.attempt(op.String(), src, func() error {
		if j.own.has(j.FS, src, info) {
			return ErrIntoItself
		}
		return nil
	})
	if err != nil {
		return err
	}

	if op == Moving {
		if moved, err := j.renameDir(src, dst); moved || err != nil {
			return err
		}
	}

	// Either dst is a new directory, or the two directories are merged. A
	// link is not followed for that, wherever it leads: it is in the way.
	created := false
	err = j.attempt("create directory", dst, func() error {
		switch existing, err := j.FS.Lstat(dst); {
		case errors.Is(err, fs.ErrNotExist):
		case err != nil:
			return err
		case existing.IsDir():
			return nil
		default:
			return ErrNotDir
		}
		// For now the owner may write, whatever the original allows.
		if err := j.FS.Mkdir(dst, info.Mode().Perm()|0o700); err != nil {
			return err
		}
		created = true
		j.keep(dst)
		return nil
	})
	if err != nil {
		return err
	}

	var entries []fs.DirEntry
	err = j.attempt(op.String(), src, func() (err error) {
		entries, err = j.FS.ReadDir(src)
		return err
	})
	if err != nil {
		return err
	}

	complete := true
	for _, e := range entries {
		from, to := filepath.Join(src, e.Name()), filepath.Join(dst, e.Name())
		child, err := j.enter(op, from, to)
		if err == nil {
			err = j.item(op, from, to, child)
		}
		switch {
		case err == errSkipped:
			complete = false
		case err != nil:
			return err
		}
	}

	if created {
		// Now that the files are in: the real permissions, and the date,
		// which putting the files in has changed.
		j.FS.Chmod(dst, info.Mode().Perm())
		j.FS.Chtimes(dst, info.ModTime())
	}
	if !complete {
		return errSkipped // something stayed behind, so the source stays too
	}
	if op == Moving {
		if err := j.attempt("delete", src, func() error { return j.FS.Remove(src) }); err != nil {
			return err
		}
	}
	j.Dirs++
	return nil
}

// renameDir moves a directory by renaming it, which only works if nothing
// has the new name and both names are on one disk. moved is false if the
// directory has to be moved piece by piece instead.
func (j *Job) renameDir(src, dst string) (moved bool, err error) {
	if _, err := j.FS.Lstat(dst); !errors.Is(err, fs.ErrNotExist) {
		return false, nil
	}
	err = j.attempt("move", src, func() error {
		err := j.FS.Rename(src, dst)
		if err != nil && !worthCopying(err) {
			return err
		}
		moved = err == nil
		return nil
	})
	if moved {
		j.keep(dst)
		j.Dirs++
	}
	return moved, err
}

// remove deletes a file, a link, or a directory with everything in it. For
// a path the user chose, listed says what it was then; for what is found
// inside a directory, listed is nil.
func (j *Job) remove(path string, listed *Target) error {
	if j.Handler.Interrupted() {
		return ErrStopped
	}
	j.Handler.Working(Deleting, path, "")

	var info fs.FileInfo
	err := j.attempt("delete", path, func() (err error) {
		if err := j.reachable(path); err != nil {
			return err
		}
		info, err = j.FS.Lstat(path)
		switch {
		case errors.Is(err, fs.ErrNotExist):
			return nil // gone already
		case err != nil:
			return err
		case listed != nil && info.IsDir() && !listed.Dir:
			return ErrBecameDir
		case listed != nil && !info.IsDir() && listed.Dir:
			return ErrNoLongerDir
		}
		return nil
	})
	if err != nil || info == nil {
		return err
	}

	// Only a real directory is emptied. A link to a directory is not one:
	// its details say "link".
	if info.IsDir() {
		var entries []fs.DirEntry
		err := j.attempt("delete", path, func() (err error) {
			entries, err = j.FS.ReadDir(path)
			return err
		})
		if err != nil {
			return err
		}
		complete := true
		for _, e := range entries {
			switch err := j.remove(filepath.Join(path, e.Name()), nil); {
			case err == errSkipped:
				complete = false
			case err != nil:
				return err
			}
		}
		if !complete {
			return errSkipped
		}
	}

	err = j.attempt("delete", path, func() error {
		if err := j.FS.Remove(path); err != nil && !errors.Is(err, fs.ErrNotExist) {
			return err
		}
		return nil
	})
	if err == nil {
		j.count(info)
	}
	return err
}
