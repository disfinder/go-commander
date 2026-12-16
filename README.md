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
- A copy keeps the permissions and the modification time of the original. It does not
  keep owners, extended attributes or hard links.
- A symbolic link is copied as a link, and deleting a link deletes only the link.
- A move is a rename where that is possible, and a copy followed by a delete where it is
  not (to another disk).
- In the destination you type, a name on its own is a name in the directory you are in
  (so F6 and a new name renames), `~` is your home directory, and a path that ends in a
  separator is a directory, which is created if it is missing.

## Building

    go build ./cmd/gocmd
    ./gocmd [directory [other directory]]

Go 1.26 or newer is needed. `gocmd --help` lists the keys.

## Checks

    go test ./...             # unit tests and scripted runs of the whole program
    scripts/crossbuild.sh     # build for every Go target
    scripts/smoke.sh          # drive the real binary in tmux and check screen and files

`scripts/crossbuild.sh` builds all 47 targets of Go 1.26. Five of them (android/386,
android/amd64, android/arm, ios/amd64, ios/arm64) cannot be linked without the Android NDK
or Xcode, so for those only the library packages are compiled.

## What is not there

- Only macOS has been used to run the program. Every other target is known to compile, not
  to work. Windows in particular has had no testing at all, and there is no way yet to
  change to another drive from inside the program.
- No menus, no command line, no mouse, no built-in viewer or editor, no archives, no
  network file systems, no configuration file.
- The colours and the keys cannot be changed yet.

## Where the code comes from

Everything in this repository was written for it. Two things should be known about how:

- Development began as an attempt to port Midnight Commander, working from its source
  code. That attempt was dropped before the first commit and none of it is in this
  repository. The code here was written afterwards, to a different design, by the same
  author who had by then read parts of that source.
- Two details deliberately follow Midnight Commander's behaviour, for compatibility: the
  extra key-name spellings its keymap files use (listed separately in
  `internal/tty/key.go`), and Escape working as a prefix key (Esc then a digit is a
  function key).

## License

No license has been chosen yet.
