# go-commander

`gocmd` is a two-panel file manager for the terminal, written in Go.

It is an original program with its own design, look and wording, and it is not a port of
another file manager. For people who come from Midnight Commander it aims to be easy to
move to: it will read that program's skin and keymap file formats, and it already
understands its key names.

The goal is one code base that builds for every operating system and CPU architecture that
Go supports, with no C code.

## Status

Early. What exists today:

- the terminal layer (`internal/tty`): screen, keys, colours, drawing, a test screen that
  lives in memory;
- text layout helpers (`internal/text`) and a configuration file reader (`internal/keyfile`);
- a placeholder screen: a frame that follows the terminal size. Press F10 to quit.

Not there yet: panels, file operations, themes, key bindings.

## Building

    go build ./cmd/gocmd
    ./gocmd

Go 1.26 or newer is needed.

## Checks

    go test ./...             # unit tests
    scripts/crossbuild.sh     # build for every Go target
    scripts/smoke.sh          # run the real binary in tmux and check the screen

`scripts/crossbuild.sh` builds all 47 targets of Go 1.26. Five of them (android/386,
android/amd64, android/arm, ios/amd64, ios/arm64) cannot be linked without the Android NDK
or Xcode, so for those only the library packages are compiled.

Only macOS has been used to run the program so far. The other targets are known to
compile, not to work.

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
