#!/bin/sh
# Smoke test: run the real gocmd binary in a real pseudo-terminal (tmux), press
# keys, and check what is on the screen. Unit tests use an in-memory screen;
# this is the check that the terminal backend works end to end.
#
# usage: scripts/smoke.sh            (builds ./gocmd first)
#
# It uses a private tmux server, so it never touches your own tmux sessions.
set -u

root=$(cd "$(dirname "$0")/.." && pwd)
cd "$root" || exit 1

if ! command -v tmux >/dev/null 2>&1; then
    echo "smoke: tmux is not installed; skipping" >&2
    exit 0
fi

go build -o gocmd ./cmd/gocmd || exit 1

sock="gocmd-smoke-$$"
tm() { tmux -L "$sock" "$@"; }
trap 'tm kill-server >/dev/null 2>&1' EXIT INT TERM

fail() {
    echo "smoke: FAIL: $1" >&2
    echo "----- screen -----" >&2
    tm capture-pane -p -t main >&2
    echo "------------------" >&2
    exit 1
}

# wait_for TEXT: poll the screen until it shows TEXT (about 5 seconds at most).
wait_for() {
    i=0
    while [ "$i" -lt 50 ]; do
        if tm capture-pane -p -t main | grep -qF -- "$1"; then
            return 0
        fi
        i=$((i + 1))
        sleep 0.1
    done
    fail "the screen never showed: $1"
}

# The pane prints the program's exit code and then stays open so it can be inspected.
tm new-session -d -s main -x 60 -y 12 "./gocmd; echo GOCMD_EXIT=\$?; cat"

wait_for "gocmd "
wait_for "60x12"
screen=$(tm capture-pane -p -t main)
echo "$screen" | head -1 | grep -q '^╭─.*─╮$' || fail "no top border"
echo "$screen" | sed -n '12p' | grep -q '^╰─.*─╯$' || fail "no bottom border"

# The frame follows the terminal size.
tm resize-window -t main -x 50 -y 10
wait_for "50x10"

# F10 quits, the exit code is 0, and the terminal is handed back in a usable
# state: the marker printed by the shell after the program is visible.
tm send-keys -t main F10
wait_for "GOCMD_EXIT=0"
if tm capture-pane -p -t main | grep -q '╭'; then
    fail "the program's screen is still visible after it exited"
fi

echo "smoke: ok"
