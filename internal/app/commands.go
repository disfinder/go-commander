// Part of go-commander.
// SPDX-License-Identifier: GPL-3.0-or-later

package app

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/disfinder/go-commander/internal/format"
	"github.com/disfinder/go-commander/internal/fsops"
	"github.com/disfinder/go-commander/internal/panel"
	"github.com/disfinder/go-commander/internal/text"
	"github.com/disfinder/go-commander/internal/tty"
	"github.com/disfinder/go-commander/internal/ui"
)

const separator = string(filepath.Separator)

func endsInSeparator(path string) bool {
	return path != "" && os.IsPathSeparator(path[len(path)-1])
}

// describe names what a command is about to work on: the one file, or how
// many there are.
func describe(selected []panel.Entry) string {
	if len(selected) == 1 {
		return `"` + text.TruncateMiddle(selected[0].Name, 40) + `"`
	}
	return fmt.Sprintf("%d items", len(selected))
}

// errDriveRelative is what resolve says to a path like "D:name".
var errDriveRelative = errors.New("after a drive letter the path must start at the top of the drive")

// resolve turns a path the user typed into a full one. Blanks around it are
// dropped. A name that does not start at a root is taken from the directory
// of the panel, and "~" stands for the home directory. A separator at the
// end is kept: it says that the path is a directory.
//
// Windows has two kinds of path that are neither. "\name" starts at the top
// of the drive one is on, which here is the drive of the panel. "D:name" is
// a name in the directory one last was in on drive D, and that is something
// this program does not keep track of, so such a path is an error.
func resolve(typed string, p *panel.Panel) (string, error) {
	typed = strings.TrimSpace(typed)
	path := typed
	if rest, ok := strings.CutPrefix(path, "~"); ok && p.Home != "" && (rest == "" || os.IsPathSeparator(rest[0])) {
		path = p.Home + rest
	}
	switch {
	case filepath.IsAbs(path):
	case filepath.VolumeName(path) != "":
		return "", errDriveRelative
	case path != "" && os.IsPathSeparator(path[0]):
		path = filepath.VolumeName(p.Dir) + path
	default:
		path = filepath.Join(p.Dir, path)
	}
	path = filepath.Clean(path)
	if endsInSeparator(typed) && !endsInSeparator(path) {
		path += separator
	}
	return path, nil
}

// typedPath resolves a path the user typed, and tells the user if it cannot
// be used. ok is false then, and also when nothing was typed.
func (m *manager) typedPath(typed string, p *panel.Panel) (path string, ok bool) {
	if strings.TrimSpace(typed) == "" {
		return "", false
	}
	path, err := resolve(typed, p)
	if err != nil {
		ui.Message(m.disp, true, "Cannot use the path", strings.TrimSpace(typed), err.Error())
		return "", false
	}
	return path, true
}

// transfer copies or moves the selected files to a place the user is asked
// for. The directory of the other panel is offered.
func (m *manager) transfer(op fsops.Op) {
	from, to := m.here(), m.there()
	selected := from.Selected()
	if len(selected) == 0 {
		return
	}
	verb := "Copy"
	if op == fsops.Moving {
		verb = "Move"
	}
	offer := m.short(to.Dir)
	if !endsInSeparator(offer) {
		offer += separator
	}
	typed, ok := ui.Prompt(m.disp, verb, fmt.Sprintf("%s %s to:", verb, describe(selected)), offer, verb)
	if !ok {
		return
	}
	dest, ok := m.typedPath(typed, from)
	if !ok {
		return
	}

	var sources []string
	for _, e := range selected {
		sources = append(sources, from.Path(e))
	}
	job := m.work(op, func(job *fsops.Job) {
		if op == fsops.Moving {
			job.Move(sources, dest)
		} else {
			job.Copy(sources, dest)
		}
	})
	m.finish(from, job)

	// A file that was renamed is followed to its new name.
	if op == fsops.Moving && len(job.Done) == 1 && filepath.Dir(filepath.Clean(dest)) == from.Dir {
		from.Select(filepath.Base(dest))
	}
}

// delete deletes the selected files, after asking.
func (m *manager) delete() {
	p := m.here()
	selected := p.Selected()
	if len(selected) == 0 {
		return
	}
	// A link to a directory is deleted as a link; nothing in the directory
	// is touched. So what counts is what the entry itself is.
	var targets []fsops.Target
	directories := 0
	for _, e := range selected {
		targets = append(targets, fsops.Target{Path: p.Path(e), Dir: e.Mode.IsDir()})
		if e.Mode.IsDir() {
			directories++
		}
	}

	// The list is as old as the last time the directory was read, and the
	// question is about the list. If a file has since become a directory,
	// "delete this file?" would be answered for a whole tree. So when the
	// disk no longer has what the list shows, nothing is deleted: the list
	// is brought up to date and the user looks again.
	//
	// This look is for the user's sake, who is spared a question about
	// something that is not there. It is not what keeps a tree safe: the
	// job is told what the list showed, and looks at every file once more
	// the moment before it deletes it. A file that cannot be examined at
	// all has not changed; the job will say what is wrong with it.
	for _, target := range targets {
		if fsops.Reachable(target.Path) != nil {
			continue // asking for this name finds another file, or none
		}
		now, err := os.Lstat(target.Path)
		if errors.Is(err, fs.ErrNotExist) || err == nil && now.IsDir() != target.Dir {
			m.reload()
			ui.Message(m.disp, false, "Not deleted",
				"The files have changed since the list was read.",
				"The list is up to date now. Look again, then delete.")
			return
		}
	}
	question := []string{"Delete " + describe(selected) + "?"}
	switch {
	case directories > 0 && len(selected) == 1:
		question = append(question, "The directory is deleted with everything in it.")
	case directories > 0:
		question = append(question, "Directories are deleted with everything in them.")
	}
	if !ui.Confirm(m.disp, "Delete", question, "Delete") {
		return
	}
	job := m.work(fsops.Deleting, func(job *fsops.Job) { job.Delete(targets) })
	m.finish(p, job)
}

// makeDir makes a directory the user is asked to name, and the directories
// above it that are missing.
func (m *manager) makeDir() {
	p := m.here()
	typed, ok := ui.Prompt(m.disp, "New directory", "Name of the new directory:", "", "Create")
	if !ok {
		return
	}
	path, ok := m.typedPath(typed, p)
	if !ok {
		return
	}
	path = filepath.Clean(path)
	if err := os.MkdirAll(path, 0o777); err != nil {
		m.alert("Cannot create the directory", path, err)
		return
	}
	m.reload()

	// The cursor goes to what was made: the directory, or the topmost of
	// several. If it was made somewhere else, the cursor stays.
	if rel, err := filepath.Rel(p.Dir, path); err == nil && rel != ".." && !strings.HasPrefix(rel, ".."+separator) {
		first, _, _ := strings.Cut(rel, separator)
		p.Select(first)
	}
}

// markPattern marks or unmarks the files that match a pattern the user is
// asked for.
func (m *manager) markPattern(mark bool) {
	verb := "Mark"
	if !mark {
		verb = "Unmark"
	}
	pattern, ok := ui.Prompt(m.disp, verb, verb+" the files that match (* and ? are wild):", "*", verb)
	if !ok {
		return
	}
	if _, err := m.here().MarkMatching(pattern, mark); err != nil {
		ui.Message(m.disp, true, "Cannot use the pattern",
			fmt.Sprintf("%q is not a pattern.", pattern),
			`A [ needs a ] to close it, and a \ needs a character after it.`)
	}
}

// work runs a job with a progress box and returns it when it is over.
func (m *manager) work(op fsops.Op, run func(*fsops.Job)) *fsops.Job {
	r := &reporter{m: m, op: op, started: m.sys.Now()}
	r.box = &ui.Progress{Title: r.words().title, Hint: "Esc stops"}
	r.job = &fsops.Job{Handler: r}
	run(r.job)
	if r.shown {
		m.disp.Pop()
	}
	return r.job
}

// finish brings the screen up to date after a job. What the job dealt with
// is no longer marked; what it left out or did not get to stays marked, so
// that the command can be given again.
func (m *manager) finish(from *panel.Panel, job *fsops.Job) {
	for _, path := range job.Done {
		if filepath.Dir(path) == from.Dir {
			from.Unmark(filepath.Base(path))
		}
	}
	m.reload()
}

const (
	// progressDelay is how long a job runs before its progress box comes
	// up. Most jobs are over sooner, and a box that flashes up for an
	// instant only irritates.
	progressDelay = 300 * time.Millisecond
	// progressInterval is the time between two paintings of the box.
	progressInterval = 50 * time.Millisecond
)

// reporter shows the user what a job is doing and asks the job's questions.
type reporter struct {
	m       *manager
	op      fsops.Op
	job     *fsops.Job
	box     *ui.Progress
	shown   bool      // the box is on the display
	started time.Time // when the job began
	painted time.Time // when the box was last painted
	stopped bool      // the user has asked for the job to end
}

type wording struct {
	title string // of the progress box
	doing string // as in "Stop copying?"
}

func (r *reporter) words() wording {
	switch r.op {
	case fsops.Moving:
		return wording{"Moving", "moving"}
	case fsops.Deleting:
		return wording{"Deleting", "deleting"}
	}
	return wording{"Copying", "copying"}
}

// Working implements fsops.Handler.
func (r *reporter) Working(_ fsops.Op, from, to string) {
	r.box.Lines = []string{r.m.short(from)}
	if to != "" {
		r.box.Lines = append(r.box.Lines, "to "+r.m.short(to))
	}
	r.box.Done, r.box.Total = 0, 0
	r.paint()
}

// Progress implements fsops.Handler.
func (r *reporter) Progress(done, total int64) {
	r.box.Done, r.box.Total = done, total
	r.paint()
}

// paint shows the progress box as it is now, unless it is too early for the
// box to come up or it was painted a moment ago.
func (r *reporter) paint() {
	now := r.m.sys.Now()
	switch {
	case !r.shown && now.Sub(r.started) < progressDelay:
		return
	case r.shown && now.Sub(r.painted) < progressInterval:
		return
	}
	if !r.shown {
		r.m.disp.Push(r.box)
		r.shown = true
	}
	if r.op == fsops.Deleting {
		r.box.Note = fmt.Sprintf("%d deleted", r.job.Files+r.job.Dirs)
	} else {
		files := "files"
		if r.job.Files == 1 {
			files = "file"
		}
		r.box.Note = fmt.Sprintf("%d %s, %s", r.job.Files, files, format.Readable(r.job.Bytes))
	}
	r.m.disp.Draw()
	r.painted = now
}

// ask puts a question to the user. The progress box steps aside meanwhile.
func (r *reporter) ask(dlg *ui.Dialog) int {
	if r.shown {
		r.m.disp.Pop()
		defer r.m.disp.Push(r.box)
	}
	return dlg.Run(r.m.disp)
}

func details(info fs.FileInfo) string {
	return format.Bytes(info.Size()) + ", " + format.DateTime(info.ModTime())
}

// Conflict implements fsops.Handler.
func (r *reporter) Conflict(c fsops.Conflict) fsops.Answer {
	dlg := &ui.Dialog{
		Title: "File exists",
		Text: []string{
			r.m.short(c.Dest),
			"",
			"Existing: " + details(c.DestInfo),
			"New:      " + details(c.SourceInfo),
		},
		Buttons: []ui.Button{
			{Label: "Replace", Key: 'r'},
			{Label: "Replace all", Key: 'a'},
			{Label: "Skip", Key: 's'},
			{Label: "Skip all", Key: 'k'},
			{Label: "Stop", Key: 't'},
		},
	}
	switch r.ask(dlg) {
	case 0:
		return fsops.Overwrite
	case 1:
		return fsops.OverwriteAll
	case 2:
		return fsops.Skip
	case 3:
		return fsops.SkipAll
	}
	return fsops.Stop
}

// Failed implements fsops.Handler.
func (r *reporter) Failed(err error) fsops.Recovery {
	title, lines := "Error", []string{err.Error()}
	if failure := (*fsops.Error)(nil); errors.As(err, &failure) {
		title, lines = "Cannot "+failure.Verb, []string{r.m.short(failure.Path), fsops.Reason(failure.Err)}
	}
	dlg := &ui.Dialog{
		Title: title,
		Text:  lines,
		Alert: true,
		Buttons: []ui.Button{
			{Label: "Retry", Key: 'r'},
			{Label: "Skip", Key: 's'},
			{Label: "Skip all", Key: 'k'},
			{Label: "Stop", Key: 't'},
		},
	}
	switch r.ask(dlg) {
	case 0:
		return fsops.Retry
	case 1:
		return fsops.SkipThis
	case 2:
		return fsops.SkipErrors
	}
	return fsops.StopJob
}

// Interrupted implements fsops.Handler: Escape asks whether to stop.
func (r *reporter) Interrupted() bool {
	for !r.stopped {
		k, ok := r.m.disp.PendingKey()
		if !ok {
			break
		}
		if k != tty.Named(tty.KeyEsc) {
			continue
		}
		dlg := &ui.Dialog{
			Title: "Stop",
			Text:  []string{"Stop " + r.words().doing + "?"},
			Buttons: []ui.Button{
				{Label: "Stop", Key: 's'},
				{Label: "Continue", Key: 'c'},
			},
		}
		r.stopped = r.ask(dlg) == 0
	}
	return r.stopped
}
