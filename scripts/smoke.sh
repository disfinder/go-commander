#!/bin/sh
# SPDX-License-Identifier: GPL-3.0-or-later
# Smoke test: run the real gocmd binary in a real pseudo-terminal (tmux), press
# keys, and check both what is on the screen and what happened to the files.
# The unit tests use a screen that lives in memory; this is the check that the
# terminal backend, the external programs and the file system work together.
#
# usage: scripts/smoke.sh            (builds ./gocmd first)
#
# It uses a private tmux server and a temporary home directory, so it touches
# neither your tmux sessions nor your files.
set -u

root=$(cd "$(dirname "$0")/.." && pwd)
cd "$root" || exit 1

if ! command -v tmux >/dev/null 2>&1; then
    echo "smoke: tmux is not installed; skipping" >&2
    exit 0
fi

go build -o gocmd ./cmd/gocmd || exit 1

work=$(mktemp -d)
sock="gocmd-smoke-$$"
tm() { tmux -L "$sock" "$@"; }
trap 'tm kill-server >/dev/null 2>&1; rm -rf "$work"' EXIT INT TERM

home="$work/home"
mkdir -p "$home/left/docs" "$home/right"
printf 'alpha\n' >"$home/left/a.txt"
printf 'guide\n' >"$home/left/docs/guide.txt"

# An "editor" that takes one key from the terminal, the way a real editor
# does (a key at a time, without waiting for Enter), and adds it to the file.
# And a "pager" that prints and ends at once.
cat >"$work/editor" <<'SCRIPT'
#!/bin/sh
printf 'EDITOR WAITS FOR A KEY'
saved=$(stty -g)
stty raw -echo
key=$(dd bs=1 count=1 2>/dev/null)
stty "$saved"
echo "$key" >>"$1"
SCRIPT
cat >"$work/pager" <<'SCRIPT'
#!/bin/sh
echo "PAGER SHOWS: $(cat "$1")"
SCRIPT
chmod +x "$work/editor" "$work/pager"

# pane is the tmux pane the helpers below look at and type into.
pane=main
screen() { tm capture-pane -p -t "$pane"; }

fail() {
    echo "smoke: FAIL: $1" >&2
    echo "----- screen -----" >&2
    screen >&2
    echo "------------------" >&2
    exit 1
}

# wait_for TEXT: poll the screen until it shows TEXT (about 5 seconds at most).
wait_for() {
    i=0
    while [ "$i" -lt 50 ]; do
        if screen | grep -qF -- "$1"; then
            return 0
        fi
        i=$((i + 1))
        sleep 0.1
    done
    fail "the screen never showed: $1"
}

# wait_until COMMAND...: poll until the command succeeds.
wait_until() {
    i=0
    while [ "$i" -lt 50 ]; do
        if "$@"; then
            return 0
        fi
        i=$((i + 1))
        sleep 0.1
    done
    fail "this never became true: $*"
}

# bottom_on N: the bottom line of both panels is line N of the screen.
bottom_on() { screen | sed -n "${1}p" | grep -q '^╰.*╯╰.*╯$'; }

press() { tm send-keys -t "$pane" "$@"; }
type_text() { tm send-keys -t "$pane" -l "$1"; }

# The pane prints the program's exit code and then stays open for inspection.
tm new-session -d -s main -x 80 -y 24 \
    "env HOME='$home' EDITOR='$work/editor' PAGER='$work/pager' '$root/gocmd' '$home/left' '$home/right'; echo GOCMD_EXIT=\$?; cat"

echo "smoke: start screen"
wait_for "╭ ~/left "
wait_for "╭ ~/right "
wait_for "F10 Quit"
bottom_on 22 || fail "the bottom of the panels is not on line 22"

echo "smoke: navigation"
press Down
wait_for "docs/"
press Enter
wait_for "╭ ~/left/docs "
wait_for "guide.txt"
press BSpace
wait_for "╭ ~/left "
press Down
wait_for "6 bytes"

echo "smoke: copy (F5)"
press F5
wait_for 'Copy "a.txt" to:'
wait_for "~/right/"
press Enter
wait_until test -f "$home/right/a.txt"
cmp -s "$home/left/a.txt" "$home/right/a.txt" || fail "the copy differs from the original"

echo "smoke: new directory (F7) and delete (F8)"
press F7
wait_for "Name of the new directory:"
type_text "made here"
press Enter
wait_until test -d "$home/left/made here"
wait_for "made here/"
press F8
wait_for 'Delete "made here"?'
press Enter
wait_until test ! -e "$home/left/made here"

echo "smoke: Esc typed twice closes a dialog at once"
press F8
wait_for "[ Delete ]"
press Escape Escape
wait_until sh -c '! tmux -L "$0" capture-pane -p -t main | grep -qF "[ Delete ]"' "$sock"

# The editor takes its keys from the terminal. The first key typed for it must
# reach it: a read of gocmd's own that was left waiting on the terminal would
# take it instead, and the editor would go on waiting. That is a race, so it
# is tried several times.
echo "smoke: edit (F4), a key typed into the editor"
press Home Down Down
wait_for "6 bytes"
round=1
for key in a b c d e f g h; do
    press F4
    wait_for "EDITOR WAITS FOR A KEY"
    press "$key"
    wait_until sh -c '[ "$(wc -l <"$0" | tr -d " ")" = "$1" ]' "$home/left/a.txt" "$((round + 1))"
    [ "$(tail -1 "$home/left/a.txt")" = "$key" ] ||
        fail "the editor was typed '$key' and got '$(tail -1 "$home/left/a.txt")'"
    wait_for "╭ ~/left "
    round=$((round + 1))
done
wait_for "22 bytes"

echo "smoke: view (F3)"
press F3
wait_for "PAGER SHOWS: alpha"
wait_for "Press Enter to go back"
press Enter
wait_for "╭ ~/left "

echo "smoke: resize"
tm resize-window -t main -x 60 -y 15
wait_until bottom_on 13
tm resize-window -t main -x 80 -y 24
wait_until bottom_on 22

echo "smoke: rename (F6)"
press F6
wait_for 'Move "a.txt" to:'
type_text "b.txt"
press Enter
wait_until test -f "$home/left/b.txt"
[ ! -e "$home/left/a.txt" ] || fail "the old name is still there after the rename"
wait_for "b.txt"

echo "smoke: quit with Esc 0, which stands for F10"
press Escape
press 0
wait_for "GOCMD_EXIT=0"
if screen | grep -q '╭'; then
    fail "the program's screen is still visible after it ended"
fi

# A program that is killed must not leave the shell with a terminal that is
# raw and on the other screen. The second window runs gocmd through a script
# that notes its process number and the terminal settings before and after
# (stty -g: the settings in one line, without the size of the window).
echo "smoke: a killed gocmd gives the terminal back"
cat >"$work/killrun" <<'SCRIPT'
#!/bin/sh
# usage: killrun WORKDIR HOME GOCMD
stty -g >"$1/stty-before"
sh -c 'echo $$ >"$1/pid"; exec env HOME="$2" "$3" "$2/left" "$2/right"' sh "$1" "$2" "$3"
echo "KILLED_EXIT=$?"
# The file gets its name once it is complete. Under its name from the start
# it would be there, and empty, before the settings are written into it.
stty -g >"$1/stty-after.part"
mv "$1/stty-after.part" "$1/stty-after"
cat
SCRIPT
chmod +x "$work/killrun"
tm new-window -d -t main -n kill "'$work/killrun' '$work' '$home' '$root/gocmd'"
pane=main:kill
wait_for "F10 Quit"
kill "$(cat "$work/pid")"
wait_for "KILLED_EXIT=143"
wait_until test -f "$work/stty-after"
cmp -s "$work/stty-before" "$work/stty-after" ||
    fail "the terminal settings are not what they were before gocmd ran:
  before: $(cat "$work/stty-before")
  after:  $(cat "$work/stty-after")"
if screen | grep -q '╭'; then
    fail "the screen of the killed program is still visible"
fi
pane=main

echo "smoke: ok"
