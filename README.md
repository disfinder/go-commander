# go-commander

`gocmd` is a two-panel file manager for the terminal, written in Go.

```
╭ ~/projects/demo ────────────────────╮╭ ~/backup ───────────────────────────╮
│ Name               Size  Modified   ││ Name               Size  Modified   │
│ ../                                 ││ ../                                 │
│ docs/                    2026-11-30 ││ notes.txt             2  2026-11-30 │
│ manual/                  2026-12-16 ││                                     │
│*src/                     2026-11-30 ││                                     │
│*build.sh             10  2026-11-30 ││                                     │
│ data.csv           4.6M  2026-11-30 ││                                     │
│ notes.txt             2  2026-11-30 ││                                     │
│ README.md          2.1K  2026-11-30 ││                                     │
│                                     ││                                     │
╰ 2 marked, 10 bytes ──────────── 7/8 ╯╰──────────────────────────────── 1/2 ╯
 -rw-r--r--  2 bytes  2026-11-30 10:15  notes.txt
 F3 View  F4 Edit  F5 Copy  F6 Move  F7 New dir  F8 Delete  F10 Quit
```

It is an original program with its own design, look and wording. It is not a port of
another file manager, though it keeps the keys that two-panel file managers have shared
since the 1980s, so anyone who has used one will find their way around.

The goal is one code base that builds for every operating system and CPU architecture that
Go supports, with no C code.

**Status:** version 1.0.0, the first release. It has many tests but has had little use so
far, and it is a program that moves and deletes files. Keep backups of what you point it
at.

## What it does

- Two panels side by side, each showing a directory: directories first, then files, by
  name. Sizes are short (`2.1K`, `4.6M`), dates are `year-month-day`.
- Copy, move, rename and delete, for the file under the cursor or for all marked files,
  with a progress box that can be stopped with Esc.
- Make directories.
- View and edit a file with the programs you already use (`$PAGER`, `$EDITOR`).
- Colours come from your terminal's own palette on its own background, so the program
  follows the colour scheme you have chosen there, light or dark.

### Keys

| Key | What it does |
|---|---|
| Up, Down, PgUp, PgDn, Home, End | move the cursor |
| Enter, Right | go into the directory under the cursor |
| Backspace, Left | go to the directory above |
| Tab | go to the other panel |
| Insert, Space | mark the file under the cursor |
| `+`, `-`, `*` | mark by pattern, unmark by pattern, invert the marks |
| F3, F4 | view the file, edit the file |
| F5, F6 | copy, move or rename |
| F7, F8 | make a directory, delete |
| F10 | quit |
| Ctrl-R, Ctrl-L | read the directories again, paint the screen afresh |
| Ctrl-U | swap the panels |
| Alt-. | show or hide hidden files |

On a keyboard without function keys, press Esc and then a digit: Esc 5 is F5, Esc 0 is F10.
Esc followed by any other key is Alt with that key, for terminals that keep the Alt key to
themselves: Esc and then `.` shows hidden files. Because Esc may be the start of such a
pair, Esc on its own takes effect after half a second. Press it twice to have it at once.

In a dialog, Tab and the arrow keys move between the buttons, Enter presses the one that
is highlighted, and the underlined letter of a button presses it directly. Esc closes the
dialog without doing anything.

### How files are treated

- A copy is first written to a temporary file next to its destination (named
  `.gocmd-….tmp`) and only takes the final name once it is complete. A copy that fails or
  is stopped half-way therefore never costs you the file it was about to replace. If the
  program is killed in the middle of a copy, that temporary file is left behind.
- Nothing is replaced without asking. When a file with the same name is in the way you
  choose: replace it, skip it, do the same for all, or stop.
- What a copy or move has itself just put in place is never replaced, whatever you
  answered. If two of the files you selected come to the same name in the destination
  (on a disk that takes `Makefile` and `makefile` for one name, say), the second is
  reported and stays where it was. The job knows its own files by the number the system
  gives each file and, because not every disk has numbers that last, by their names too.
- A copy keeps the permissions and the modification time of the original. It does not
  keep owners, extended attributes or hard links.
- A symbolic link is copied as a link, and deleting a link deletes only the link. Links
  are never followed: not in what is copied, and not in the destination, where a link
  that has the name of a directory being copied is in the way, as a file would be. A link
  is never put in the place of the file it points to.
- A move is a rename where that is possible, and a copy followed by a delete where it is
  not (to another disk). As with `mv`, nothing is forced onto the disk before the original
  is deleted.
- Delete asks first, and says so when a directory goes with everything in it. The panels
  show the directory as it was last read (Ctrl-R reads it again). If what you are about
  to delete has changed on the disk since, nothing is deleted: the list is read again and
  you are asked to look again. And each file is looked at once more the moment before it
  is deleted: a file that has become a directory while the question was on the screen is
  left alone and reported, and so is a directory that is one no longer.
- In the destination you type, a name on its own is a name in the directory you are in
  (so F6 and a new name renames), `~` is your home directory, and a path that ends in a
  separator is a directory, which is created if it is missing. A new name may be the old
  one in other capitals, also on a disk where that is the same name.

### Viewer and editor

F3 runs `$PAGER` on the file and F4 runs `$VISUAL`, or else `$EDITOR`. As for `git` and
`man`, what these variables hold is given to the shell, so it can carry options, and a
program whose path has a blank in it can be quoted:

    EDITOR='"/Applications/Sublime Text.app/Contents/SharedSupport/bin/subl" -w'

Without them F3 runs `less` (or `more`) and F4 runs `vi`. A viewer that only prints the
file and ends would have its output wiped off at once, so after one that ends within a
quarter of a second you are asked to press Enter.

What you type right after F3 or F4, before the other program is up, is left for that
program. A key that `gocmd` had already read by then is dropped: it is not acted on when
the other program ends.

### Skins and keymaps of Midnight Commander

If you have skin or keymap files for Midnight Commander, `gocmd` can use them:

    gocmd --skin /usr/share/mc/skins/dark.ini --keymap ~/my.keymap

Both are given by file name; nothing is searched for and nothing is read that you did not
name.

- A skin sets the colours and the line characters. `gocmd` uses the groups `[core]`,
  `[dialog]`, `[error]`, `[statusbar]`, `[buttonbar]`, `[filehighlight]` (the entries for
  directories, links, broken links, programs and devices), `[aliases]` and `[Lines]`. The
  rest of a skin is about things `gocmd` does not have and is ignored. The layout of the
  screen stays `gocmd`'s own.
- A keymap sets the keys. `gocmd` reads the groups `[filemanager]` and `[panel]`. An
  action that the file names gets exactly the keys the file gives it. A key that the file
  gives to something `gocmd` does not have does nothing. Key names that cannot be read are
  reported when the program starts.

## Installing

With Go 1.26 or newer:

    go install github.com/disfinder/go-commander/cmd/gocmd@latest

This builds the latest release from its source and puts `gocmd` where Go puts programs,
`$(go env GOPATH)/bin`. There are no ready-made binaries or packages yet.

## Building

In a copy of the repository:

    make                  # build ./gocmd for this machine
    ./gocmd [directory [other directory]]

    make linux-arm64      # build dist/gocmd-linux-arm64, for aarch64 GNU/Linux
    make cross GOOS=freebsd GOARCH=amd64     # or for any other system Go has
    make help             # the other targets

Go 1.26 or newer is needed, and nothing else: no C compiler and no cross toolchain,
whatever the target. The binaries in `dist/` do not depend on a C library, so the one for
Linux runs on any distribution. Without `make`, `go build ./cmd/gocmd` does the first of
these. `gocmd --help` lists the keys.

## Checks

    go test ./...             # unit tests and scripted runs of the whole program
    scripts/crossbuild.sh     # build for every Go target
    scripts/smoke.sh          # drive the real binary in tmux and check screen and files

`make check`, `make every-target` and `make smoke` run them; `make check` also runs
`gofmt` and `go vet`, and runs the tests of copy, move and delete a second time with
`FSOPS_FORGETFUL=1`: on a file system that gives a file another number every time it is
asked, to see that nothing depends on those numbers alone.

`scripts/crossbuild.sh` builds all 47 targets of Go 1.26. Five of them (android/386,
android/amd64, android/arm, ios/amd64, ios/arm64) cannot be linked without the Android NDK
or Xcode, so for those only the library packages are compiled.

`.github/workflows/checks.yml` runs the same checks on GitHub, on Linux, macOS and Windows,
on every push.

### What has run where

| System | What was run |
|---|---|
| macOS (arm64) | all tests, the smoke test, and the program by hand |
| Linux (arm64 in a container, amd64 on GitHub) | all tests and the smoke test |
| A FAT volume under Linux (the same two places) | the tests of copy, move and delete |
| Windows (amd64 on GitHub) | all tests, but for the few that need Unix permissions or a shell; the program itself has not been started in a Windows console |
| js/wasm (under Node.js) | all tests; the program itself needs a terminal, which a browser tab is not |
| The BSDs, Plan 9 and the other targets | nothing: they compile, and that is all that is known |

The tests drive the whole program, but on a screen that lives in memory. What they cannot
show is how the program gets on with a real terminal. That is what the smoke test is for,
and it runs on macOS and Linux only.

No system can run every test: one that keeps no permissions cannot try what happens to a
file that must not be read, and one that tells `Readme` from `README` cannot try what
happens where the two are one name. The checks on GitHub list, for each system, the
tests that were skipped and why.

On macOS `gocmd` reads the keyboard through a terminal device of its own, because the one
in the terminal library can lose the first key typed into a viewer or editor there. The
other systems use the library's device.

### Memory sticks (FAT and exFAT)

These file systems keep no permissions and no links, and take `Readme` and `README` for
one name. Under Linux a file on them has not even a number that lasts. That is why the
tests of copy, move and delete also run on a FAT volume.

- A copy to such a disk loses its permissions, and that is not reported. Under Linux a
  link cannot be put there, and that is reported, for each link. (macOS writes a file
  there that it then treats as a link.)
- On macOS the system keeps what such a disk has no place for in a second file, named
  `._name`, next to each file. To `gocmd` these are files like any other: it lists them
  with the hidden files, and copies and deletes them as it finds them. On a Mac the tests
  have not been run on such a disk, beyond a few by hand, because of these extra files.

## What is not there

- The program has been used on macOS and Linux only (see the table above).
- Text that is pasted into a dialog is typed in key by key; a line break in it presses
  Enter.
- No menus, no command line, no mouse, no built-in viewer or editor, no archives, no
  network file systems.
- No configuration file. Colours and keys can be changed only with the two options above.

### Windows

The tests pass on Windows, on GitHub's machines, and they include the scripted runs of
the whole program: copy, move, delete and the rest. Nobody has yet used the program in a
Windows console, so how it draws there and how it reads the keyboard is not known.

- There is no way yet to change to another drive from inside the program; start it with
  the directories you want.
- In a path you type, `\name` starts at the top of the drive the panel is on. `D:name`
  (a drive letter without a full path) is refused.
- Files whose names end in a dot or a blank are refused for copy, move and delete, because
  Windows would act on the file that has the name without that ending.
- A file with a long name has a second, short one there (`LONGFI~1.TXT`). The two are
  known to be one file, by the number Windows gives it.
- Two gaps that are known from reading and were never tried: a junction is listed as a
  special file and cannot be entered or copied, and a relative link to a directory that is
  copied before its target may come out as a link to a file.

### If you test it yourself

The tests in this repository press fixed keys in directories made for the test. If you
drive `gocmd` with random keys, confine it first: it is a file manager, it can walk to any
directory, and it deletes what it is pointed at once Enter confirms. A run like that, by a
reviewing tool during development, began to delete the temporary directory of the machine
it ran on.

## Where the code comes from

All code in this repository was written for it, by Claude (an AI model made by Anthropic)
working in Claude Code, at the direction of the repository's owner. This should be known
about how:

- Development began as an attempt to port Midnight Commander, working from its source
  code. That attempt was dropped before the first commit and none of it is in this
  repository. The code here was written afterwards, to a different design, by the same
  author who had by then read parts of that source.
- Two details deliberately follow Midnight Commander's behaviour, for compatibility: the
  extra key-name spellings its keymap files use (listed separately in
  `internal/tty/key.go`), and Escape working as a prefix key (Esc then a digit is a
  function key).
- Reading skin and keymap files needs the names those files use. The skin format was
  taken from the "Skins" section of Midnight Commander's manual page. The manual does not
  list the action names of keymap files, so those were read off the keymap file installed
  with Midnight Commander: the names only, for the two groups `gocmd` reads. No colours and
  no key bindings were taken; the built-in look and keys are `gocmd`'s own.
- Two tests read the skins and keymaps of a Midnight Commander that is installed on the
  machine, to check that real files load. They are skipped where there is none, and no such
  file is part of this repository.

## License

Copyright (C) 2026 the go-commander authors.

go-commander is free software: you can redistribute it and/or modify it under the terms of
the GNU General Public License as published by the Free Software Foundation, either
version 3 of the License, or (at your option) any later version.

go-commander is distributed in the hope that it will be useful, but WITHOUT ANY WARRANTY;
without even the implied warranty of MERCHANTABILITY or FITNESS FOR A PARTICULAR PURPOSE.
See the GNU General Public License for more details.

The full text is in [LICENSE](LICENSE).

This is also the license of Midnight Commander. Given how this program came about (see
"Where the code comes from"), it is the license whose terms are right whichever way that
history is looked at.

The libraries `gocmd` is built with have licenses that go together with this one: tcell
and encoding (Apache 2.0), displaywidth, uax29 and go-colorful (MIT), and the Go project's
sys, term and text (BSD).
