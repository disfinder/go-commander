// Part of go-commander.
// SPDX-License-Identifier: GPL-3.0-or-later

package fsops

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"golang.org/x/sys/windows"
)

// shortName returns the short name that Windows has given the file at path
// next to its long one, or the long one again if it has given none.
func shortName(t *testing.T, path string) string {
	t.Helper()
	long, err := windows.UTF16PtrFromString(path)
	if err != nil {
		t.Fatal(err)
	}
	buf := make([]uint16, 1024)
	n, err := windows.GetShortPathName(long, &buf[0], uint32(len(buf)))
	if err != nil || n == 0 || int(n) > len(buf) {
		t.Fatalf("short name of %s: %v", path, err)
	}
	return filepath.Base(windows.UTF16ToString(buf[:n]))
}

// On Windows a file with a long name has a second, short one, and the two
// have little in common: LongFileName.txt is also LONGFI~1.TXT. A file that
// is really called by such a short name therefore lands on the first one.
// No comparing of names finds that out; the number of the file does.
func TestTwoSourcesForOneNameWhereOneIsAShortName(t *testing.T) {
	root := t.TempDir()
	dst := mkdirAll(t, filepath.Join(root, "dst"))
	first := filepath.Join(root, "a", "LongFileName.txt")
	write(t, first, "from a")
	short := shortName(t, first)
	if strings.EqualFold(short, "LongFileName.txt") {
		t.Skip("this volume gives files no short names")
	}
	second := filepath.Join(root, "b", short)
	write(t, second, "from b")

	h := &fake{t: t, recovery: []Recovery{SkipThis}}
	j := &Job{Handler: h}
	if err := j.Move([]string{first, second}, dst); err != nil {
		t.Fatal(err)
	}
	h.done()
	if len(h.failures) != 1 {
		t.Fatalf("%d failures, want 1", len(h.failures))
	}
	wantFailure(t, h.failures[0], "move", second, ErrCollision)
	if read(t, filepath.Join(dst, "LongFileName.txt")) != "from a" || read(t, second) != "from b" {
		t.Errorf("a file was lost")
	}
	if entries, _ := os.ReadDir(dst); len(entries) != 1 {
		t.Errorf("the destination holds %d files, want the one", len(entries))
	}
}

// The numbers themselves: one for a file under all its names, another for
// its neighbour, and for a link its own, not that of what it leads to.
func TestFileIDOnWindows(t *testing.T) {
	root := t.TempDir()
	a, b := filepath.Join(root, "LongFileName.txt"), filepath.Join(root, "other.txt")
	write(t, a, "a")
	write(t, b, "b")
	id := func(path string) [2]uint64 {
		t.Helper()
		info, err := os.Lstat(path)
		if err != nil {
			t.Fatal(err)
		}
		got, ok := fileID(path, info)
		if !ok {
			t.Fatalf("no number for %s", path)
		}
		return got
	}
	if id(a) != id(filepath.Join(root, "LONGFILENAME.TXT")) {
		t.Errorf("one file has two numbers under two spellings of its name")
	}
	if short := shortName(t, a); !strings.EqualFold(short, "LongFileName.txt") && id(a) != id(filepath.Join(root, short)) {
		t.Errorf("one file has two numbers under its long and its short name")
	}
	if id(a) == id(b) {
		t.Errorf("two files have one number")
	}
	if id(root) == id(a) {
		t.Errorf("a directory and a file in it have one number")
	}
	link := filepath.Join(root, "link")
	if err := os.Symlink(a, link); err == nil && id(link) == id(a) {
		t.Errorf("a link has the number of the file it leads to")
	}
	if _, ok := fileID(filepath.Join(root, "missing"), nil); ok {
		t.Errorf("a file that is not there has a number")
	}
}
