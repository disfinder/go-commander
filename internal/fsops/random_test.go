// Part of go-commander.
// SPDX-License-Identifier: GPL-3.0-or-later

package fsops

import (
	"errors"
	"fmt"
	"io/fs"
	"math/rand/v2"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"testing"
)

// This file checks the promises of the package on many random cases rather
// than on chosen ones: random trees are copied and moved onto other random
// trees, with random answers to every question and a stop at a random moment,
// and afterwards every file is accounted for.

// leaves maps the path of every file and link below a directory to what it
// holds ("F:" and the content, or "L:" and where the link points), and the
// path of every directory to "D".
type leaves map[string]string

func scan(t *testing.T, root string) leaves {
	t.Helper()
	out := leaves{}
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
			target, err := os.Readlink(path)
			if err != nil {
				return err
			}
			out[rel] = "L:" + target
		case d.IsDir():
			out[rel] = "D"
		default:
			data, err := os.ReadFile(path)
			if err != nil {
				return err
			}
			out[rel] = "F:" + string(data)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	return out
}

// grow fills a directory with a random tree. Names come from a small set, so
// that two trees made this way have many names in common. label goes into
// the content of every file, which makes it say where it came from.
//
// With links set, some entries are symbolic links, of the kinds that have
// caused trouble: links that lead nowhere, links to a neighbour (which may be
// a directory), and, if mirror names another tree, links to the entry that
// has the same place in that tree.
func grow(t *testing.T, r *rand.Rand, root, mirror, label string, depth int, links bool) {
	t.Helper()
	growDir(t, r, root, root, mirror, label, depth, links)
}

func growDir(t *testing.T, r *rand.Rand, root, dir, mirror, label string, depth int, links bool) {
	t.Helper()
	all := []string{"a", "b", "c", "d"}
	names := append([]string(nil), all...)
	r.Shuffle(len(names), func(i, j int) { names[i], names[j] = names[j], names[i] })
	for _, name := range names[:r.IntN(len(names)+1)] {
		path := filepath.Join(dir, name)
		switch roll := r.IntN(20); {
		case roll < 8 && depth > 0:
			if err := os.Mkdir(path, 0o755); err != nil {
				t.Fatal(err)
			}
			growDir(t, r, root, path, mirror, label, depth-1, links)
		case roll < 10 && links:
			if err := os.Symlink(label+"-nowhere-"+name, path); err != nil {
				t.Fatal(err)
			}
		case roll < 12 && links:
			if err := os.Symlink(all[r.IntN(len(all))], path); err != nil {
				t.Fatal(err)
			}
		case roll < 14 && links && mirror != "":
			rel, _ := filepath.Rel(root, path)
			if err := os.Symlink(filepath.Join(mirror, rel), path); err != nil {
				t.Fatal(err)
			}
		default:
			content := label + ":" + path + strings.Repeat("x", r.IntN(40))
			if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
				t.Fatal(err)
			}
		}
	}
}

// chance answers the questions of a job at random and remembers what it
// agreed to.
type chance struct {
	r        *rand.Rand
	stopAt   int // Interrupted says yes from this call on; 0 is never
	polls    int
	replaced map[string]bool // the destinations the "user" agreed to replace
	all      bool            // ... or all of them from some point on
	failures []error
}

func (c *chance) Working(Op, string, string) {}
func (c *chance) Progress(int64, int64)      {}

func (c *chance) Conflict(k Conflict) Answer {
	switch roll := c.r.IntN(20); {
	case roll < 7:
		c.replaced[k.Dest] = true
		return Overwrite
	case roll < 14:
		return Skip
	case roll < 16:
		c.replaced[k.Dest] = true
		c.all = true
		return OverwriteAll
	case roll < 18:
		return SkipAll
	}
	return Stop
}

func (c *chance) Failed(err error) Recovery {
	c.failures = append(c.failures, err)
	switch c.r.IntN(10) {
	case 0:
		return SkipErrors
	case 1:
		return StopJob
	}
	return SkipThis
}

func (c *chance) Interrupted() bool {
	c.polls++
	return c.stopAt > 0 && c.polls >= c.stopAt
}

func symlinksWork(t *testing.T) bool {
	t.Helper()
	dir := t.TempDir()
	return os.Symlink("x", filepath.Join(dir, "probe")) == nil
}

func TestRandomCopiesAndMoves(t *testing.T) {
	links := symlinksWork(t)
	rounds := 600
	if testing.Short() {
		rounds = 80
	}
	// FSOPS_ROUNDS=20000 go test ./internal/fsops -run TestRandomCopiesAndMoves
	if n, err := strconv.Atoi(os.Getenv("FSOPS_ROUNDS")); err == nil && n > 0 {
		rounds = n
	}
	for seed := 1; seed <= rounds; seed++ {
		r := rand.New(rand.NewPCG(uint64(seed), 99))
		root := t.TempDir()
		// Two source trees, so that two sources can want the same name in
		// the destination.
		dst := filepath.Join(root, "dst")
		sources := []string{filepath.Join(root, "one"), filepath.Join(root, "two")}
		for _, dir := range append([]string{dst}, sources...) {
			if err := os.Mkdir(dir, 0o755); err != nil {
				t.Fatal(err)
			}
		}
		grow(t, r, dst, "", "dst", 3, links)
		for i, src := range sources {
			grow(t, r, src, dst, fmt.Sprintf("src%d", i), 3, links)
		}

		op := Copying
		if r.IntN(2) == 0 {
			op = Moving
		}
		var fsys FS = OS{}
		otherDisk := r.IntN(3) == 0
		if otherDisk {
			fsys = faultFS{rename: twoDisks(dst)}
		}
		h := &chance{r: r, replaced: map[string]bool{}}
		if r.IntN(4) == 0 {
			h.stopAt = 1 + r.IntN(12)
		}
		j := &Job{Handler: h, FS: fsys, chunk: 16}

		var selected []string
		for _, src := range sources {
			entries, err := os.ReadDir(src)
			if err != nil {
				t.Fatal(err)
			}
			for _, e := range entries {
				selected = append(selected, filepath.Join(src, e.Name()))
			}
		}
		r.Shuffle(len(selected), func(i, k int) { selected[i], selected[k] = selected[k], selected[i] })

		before := []leaves{scan(t, sources[0]), scan(t, sources[1])}
		dstBefore := scan(t, dst)
		var err error
		if op == Moving {
			err = j.Move(selected, dst)
		} else {
			err = j.Copy(selected, dst)
		}
		after := []leaves{scan(t, sources[0]), scan(t, sources[1])}
		dstAfter := scan(t, dst)

		what := fmt.Sprintf("seed %d (%v, other disk %v, stop at %d)", seed, op, otherDisk, h.stopAt)
		fail := func(format string, args ...any) {
			t.Helper()
			t.Errorf("%s: %s\n  one before: %v\n  two before: %v\n  dst before: %v\n  one after:  %v\n  two after:  %v\n  dst after:  %v",
				what, fmt.Sprintf(format, args...), show(before[0]), show(before[1]), show(dstBefore),
				show(after[0]), show(after[1]), show(dstAfter))
		}

		if err != nil && !errors.Is(err, ErrStopped) {
			fail("the job returned %v", err)
		}
		// The things that can go wrong here: a file and a directory with one
		// name, a link in the place of a directory, a link that would
		// replace what it points to, and two sources for one name.
		for _, failure := range h.failures {
			if !errors.Is(failure, ErrIsDir) && !errors.Is(failure, ErrNotDir) &&
				!errors.Is(failure, ErrSameFile) && !errors.Is(failure, ErrCollision) {
				fail("unexpected failure: %v", failure)
			}
		}
		for _, tree := range append([]leaves{dstAfter}, after...) {
			for path := range tree {
				if strings.Contains(path, ".gocmd-") {
					fail("a temporary file was left: %s", path)
				}
			}
		}

		// Nothing that was in a source is lost. A file holds where it came
		// from, so "arrived" cannot be mistaken.
		for i := range sources {
			for path, was := range before[i] {
				stayed := after[i][path] == was
				// Two links can hold the same text. For a link it is enough
				// that one like it is at the destination.
				isLink := strings.HasPrefix(was, "L:")
				arrived := dstAfter[path] == was && (isLink || dstBefore[path] != was)
				switch {
				case was == "D":
					if op == Copying && !stayed {
						fail("a source directory is gone after a copy: %s", path)
					}
				case op == Copying && !stayed:
					fail("the source %s changed or is gone after a copy: now %q", path, after[i][path])
				case op == Moving && !stayed && !arrived:
					fail("%s is lost: it is neither where it was nor where it was to go", path)
				case op == Moving && stayed && arrived && !isLink:
					fail("%s was copied but not removed from its old place", path)
				}
			}
		}

		// Nothing that was in the destination is lost, except what the
		// "user" agreed to have replaced, and that holds what replaced it.
		fromASource := func(path, now string) bool {
			return now != "" && now != "D" && (now == before[0][path] || now == before[1][path])
		}
		for path, was := range dstBefore {
			now := dstAfter[path]
			agreed := h.all || h.replaced[filepath.Join(dst, filepath.FromSlash(path))]
			switch {
			case now == was:
			case was == "D":
				fail("the destination directory %s is gone or is no directory any more: %q", path, now)
			case agreed && fromASource(path, now):
			default:
				fail("the destination %s was %q and is now %q, and nobody agreed to that", path, was, now)
			}
		}
		// A file is never replaced by a link that points to it: that would
		// be a link to itself, whoever agreed to what.
		for path, was := range dstBefore {
			own := "L:" + filepath.Join(dst, filepath.FromSlash(path))
			if strings.HasPrefix(was, "F:") && dstAfter[path] == own {
				fail("the destination file %s was replaced by a link to itself", path)
			}
		}
		// And nothing appears that did not come from a source.
		for path, now := range dstAfter {
			_, old := dstBefore[path]
			isDir := now == "D" && (before[0][path] == "D" || before[1][path] == "D")
			if !old && !isDir && !fromASource(path, now) {
				fail("%s appeared in the destination with %q, which no source had there", path, now)
			}
		}

		// What the job says it finished is finished.
		for _, done := range j.Done {
			i := 0
			if strings.HasPrefix(done, sources[1]+string(filepath.Separator)) {
				i = 1
			}
			name := filepath.Base(done)
			for path, was := range before[i] {
				if path != name && !strings.HasPrefix(path, name+"/") {
					continue
				}
				if dstAfter[path] != was {
					fail("%s counts as done, but %s did not arrive: %q", done, path, dstAfter[path])
				}
				if _, still := after[i][path]; op == Moving && still {
					fail("%s counts as moved, but %s is still in the source", done, path)
				}
			}
		}
		if t.Failed() {
			return
		}
	}
}

func show(l leaves) string {
	var lines []string
	for path, what := range l {
		if len(what) > 30 {
			what = what[:30] + "..."
		}
		lines = append(lines, path+"="+what)
	}
	sort.Strings(lines)
	return strings.Join(lines, " | ")
}

func TestRandomDeletes(t *testing.T) {
	links := symlinksWork(t)
	for seed := 1; seed <= 150; seed++ {
		r := rand.New(rand.NewPCG(uint64(seed), 7))
		root := t.TempDir()
		victims, bystanders := filepath.Join(root, "victims"), filepath.Join(root, "bystanders")
		for _, dir := range []string{victims, bystanders} {
			if err := os.Mkdir(dir, 0o755); err != nil {
				t.Fatal(err)
			}
		}
		grow(t, r, victims, bystanders, "v", 3, links)
		grow(t, r, bystanders, "", "b", 2, false)
		// Links from the victims to the bystanders: deleting must not follow.
		if links {
			os.Symlink(bystanders, filepath.Join(victims, "to-bystanders"))
			os.Symlink(filepath.Join("..", "bystanders"), filepath.Join(victims, "to-bystanders-2"))
		}

		entries, _ := os.ReadDir(victims)
		var chosen, spared []string
		for _, e := range entries {
			if r.IntN(3) > 0 {
				chosen = append(chosen, filepath.Join(victims, e.Name()))
			} else {
				spared = append(spared, e.Name())
			}
		}
		before := scan(t, root)
		h := &chance{r: r, replaced: map[string]bool{}}
		if r.IntN(4) == 0 {
			h.stopAt = 1 + r.IntN(6)
		}
		j := &Job{Handler: h}
		err := j.Delete(asListed(chosen...))
		after := scan(t, root)

		what := fmt.Sprintf("seed %d (stop at %d)", seed, h.stopAt)
		if err != nil && !errors.Is(err, ErrStopped) {
			t.Fatalf("%s: Delete = %v", what, err)
		}
		if len(h.failures) != 0 {
			t.Fatalf("%s: failures: %v", what, h.failures)
		}
		for path, was := range before {
			top := strings.SplitN(strings.TrimPrefix(path, "victims/"), "/", 2)[0]
			selected := strings.HasPrefix(path, "victims/") && containsBase(chosen, top)
			if !selected && after[path] != was {
				t.Fatalf("%s: %s was not selected and is now %q (was %q)", what, path, after[path], was)
			}
		}
		for _, done := range j.Done {
			rel, _ := filepath.Rel(root, done)
			for path := range after {
				if path == filepath.ToSlash(rel) || strings.HasPrefix(path, filepath.ToSlash(rel)+"/") {
					t.Fatalf("%s: %s counts as deleted but %s is still there", what, rel, path)
				}
			}
		}
		if err == nil && len(j.Done) != len(chosen) {
			t.Fatalf("%s: the job ran to its end but finished %d of %d", what, len(j.Done), len(chosen))
		}
		_ = spared
	}
}

func containsBase(paths []string, name string) bool {
	for _, p := range paths {
		if filepath.Base(p) == name {
			return true
		}
	}
	return false
}
