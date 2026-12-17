// Part of go-commander.
// SPDX-License-Identifier: GPL-3.0-or-later

package tty

import (
	"fmt"
	"os"
	"testing"
	"time"

	"golang.org/x/sys/unix"
)

// openPTY returns the controlling end of a new pseudo-terminal and the path
// of its terminal end. Writing to the controlling end is typing.
func openPTY(t *testing.T) (keyboard *os.File, terminal string) {
	t.Helper()
	keyboard, err := os.OpenFile("/dev/ptmx", os.O_RDWR, 0)
	if err != nil {
		t.Skipf("no pseudo-terminal: %v", err)
	}
	t.Cleanup(func() { keyboard.Close() })
	fd := int(keyboard.Fd())
	if err := unix.IoctlSetInt(fd, unix.TIOCPTYGRANT, 0); err != nil {
		t.Fatal(err)
	}
	if err := unix.IoctlSetInt(fd, unix.TIOCPTYUNLK, 0); err != nil {
		t.Fatal(err)
	}
	// The terminal end has the same device number under another name.
	var st unix.Stat_t
	if err := unix.Fstat(fd, &st); err != nil {
		t.Fatal(err)
	}
	terminal = fmt.Sprintf("/dev/ttys%03d", unix.Minor(uint64(st.Rdev)))
	if _, err := os.Stat(terminal); err != nil {
		t.Fatalf("the terminal end of the pseudo-terminal is not where it was expected: %v", err)
	}
	return keyboard, terminal
}

// typeKeys types on the keyboard end. It must not take long: a write that
// waits means that nobody has the terminal open.
func typeKeys(t *testing.T, keyboard *os.File, keys string) {
	t.Helper()
	done := make(chan error, 1)
	go func() {
		_, err := keyboard.WriteString(keys)
		done <- err
	}()
	select {
	case err := <-done:
		if err != nil {
			t.Fatalf("typing %q: %v", keys, err)
		}
	case <-time.After(2 * time.Second):
		t.Fatalf("typing %q did not get through", keys)
	}
}

// readResult is what one call of Read gave.
type readResult struct {
	data string
	err  error
}

// readInBackground calls Read once, on another goroutine.
func readInBackground(tt *macTTY) <-chan readResult {
	done := make(chan readResult, 1)
	go func() {
		buf := make([]byte, 64)
		n, err := tt.Read(buf)
		done <- readResult{string(buf[:n]), err}
	}()
	return done
}

func within(t *testing.T, limit time.Duration, done <-chan readResult, what string) readResult {
	t.Helper()
	select {
	case r := <-done:
		return r
	case <-time.After(limit):
		t.Fatalf("%s: the read did not come back within %v", what, limit)
		return readResult{}
	}
}

func startTTY(t *testing.T, terminal string) *macTTY {
	t.Helper()
	tt, err := newMacTTY(terminal)
	if err != nil {
		t.Fatal(err)
	}
	if err := tt.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { tt.Stop() })
	return tt
}

func TestMacTTYReadsWhatIsTyped(t *testing.T) {
	keyboard, terminal := openPTY(t)
	tt := startTTY(t, terminal)

	done := readInBackground(tt)
	// Nothing typed: the read waits, through several of its short naps.
	select {
	case r := <-done:
		t.Fatalf("a read came back with %q, %v although nothing was typed", r.data, r.err)
	case <-time.After(350 * time.Millisecond):
	}
	typeKeys(t, keyboard, "a")
	if r := within(t, time.Second, done, "after a key"); r.data != "a" || r.err != nil {
		t.Errorf("read %q, %v; want the key", r.data, r.err)
	}

	// Raw: a key is delivered at once, without Enter, and Ctrl-C is a key.
	typeKeys(t, keyboard, "\x03")
	if r := within(t, time.Second, readInBackground(tt), "Ctrl-C"); r.data != "\x03" {
		t.Errorf("read %q, want Ctrl-C as a character", r.data)
	}
}

// The point of it all: once Drain has returned, no read of ours is waiting on
// the terminal, so the next key goes to whoever has the terminal next.
func TestMacTTYDrainLeavesNoReadWaiting(t *testing.T) {
	keyboard, terminal := openPTY(t)
	tt := startTTY(t, terminal)

	done := readInBackground(tt)
	time.Sleep(50 * time.Millisecond) // let it get into the kernel
	began := time.Now()
	if err := tt.Drain(); err != nil {
		t.Fatal(err)
	}
	if took := time.Since(began); took > 400*time.Millisecond {
		t.Errorf("Drain took %v", took)
	}
	if r := within(t, 100*time.Millisecond, done, "after Drain"); r.data != "" || r.err != nil {
		t.Errorf("the read that was waiting came back with %q, %v; want nothing", r.data, r.err)
	}
	// A read that starts now does not touch the terminal at all.
	if r := within(t, 50*time.Millisecond, readInBackground(tt), "a read after Drain"); r.data != "" || r.err != nil {
		t.Errorf("a read after Drain gave %q, %v", r.data, r.err)
	}
	if err := tt.Stop(); err != nil {
		t.Fatal(err)
	}

	// Another program takes the terminal and gets every key.
	other, err := os.OpenFile(terminal, os.O_RDWR|unix.O_NOCTTY, 0)
	if err != nil {
		t.Fatal(err)
	}
	defer other.Close()
	typeKeys(t, keyboard, "hello\n")
	line := make(chan string, 1)
	go func() {
		buf := make([]byte, 64)
		n, _ := other.Read(buf)
		line <- string(buf[:n])
	}()
	select {
	case got := <-line:
		if got != "hello\n" {
			t.Errorf("the other program read %q, want all of what was typed", got)
		}
	case <-time.After(2 * time.Second):
		t.Errorf("the other program got nothing")
	}
}

func terminalMode(t *testing.T, terminal string) (canonical, echo bool, vmin, vtime uint8) {
	t.Helper()
	f, err := os.OpenFile(terminal, os.O_RDWR|unix.O_NOCTTY, 0)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	tio, err := unix.IoctlGetTermios(int(f.Fd()), unix.TIOCGETA)
	if err != nil {
		t.Fatal(err)
	}
	return tio.Lflag&unix.ICANON != 0, tio.Lflag&unix.ECHO != 0, tio.Cc[unix.VMIN], tio.Cc[unix.VTIME]
}

func TestMacTTYStopPutsTheTerminalBack(t *testing.T) {
	_, terminal := openPTY(t)
	canonical, echo, vmin, vtime := terminalMode(t, terminal)
	if !canonical || !echo {
		t.Fatalf("a fresh terminal should take lines and echo them")
	}

	tt := startTTY(t, terminal)
	if c, e, _, _ := terminalMode(t, terminal); c || e {
		t.Errorf("while the screen has the terminal it must be raw: lines %v, echo %v", c, e)
	}
	if err := tt.Stop(); err != nil {
		t.Fatal(err)
	}
	if c, e, m, tm := terminalMode(t, terminal); c != canonical || e != echo || m != vmin || tm != vtime {
		t.Errorf("after Stop: lines %v, echo %v, min %d, time %d; want what it was: %v, %v, %d, %d",
			c, e, m, tm, canonical, echo, vmin, vtime)
	}

	// And it can be taken again.
	if err := tt.Start(); err != nil {
		t.Fatal(err)
	}
	if c, _, _, _ := terminalMode(t, terminal); c {
		t.Errorf("after a second Start the terminal is not raw")
	}
}

func TestMacTTYWorksAgainAfterStopAndStart(t *testing.T) {
	keyboard, terminal := openPTY(t)
	tt := startTTY(t, terminal)
	tt.Drain()
	tt.Stop()
	if err := tt.Start(); err != nil {
		t.Fatal(err)
	}
	done := readInBackground(tt)
	time.Sleep(50 * time.Millisecond)
	typeKeys(t, keyboard, "z")
	if r := within(t, time.Second, done, "after a restart"); r.data != "z" || r.err != nil {
		t.Errorf("read %q, %v", r.data, r.err)
	}
}

// A terminal that goes away must end the read with an error. It must not
// leave it waiting for ever, nor spinning.
func TestMacTTYNoticesThatTheTerminalIsGone(t *testing.T) {
	keyboard, terminal := openPTY(t)
	tt := startTTY(t, terminal)
	done := readInBackground(tt)
	time.Sleep(50 * time.Millisecond)
	keyboard.Close()
	if r := within(t, 2*time.Second, done, "after the terminal went away"); r.err == nil {
		t.Errorf("the read came back with %q and no error", r.data)
	}
}

func TestMacTTYWindowSize(t *testing.T) {
	_, terminal := openPTY(t)
	end, err := os.OpenFile(terminal, os.O_RDWR|unix.O_NOCTTY, 0)
	if err != nil {
		t.Fatal(err)
	}
	defer end.Close()
	if err := unix.IoctlSetWinsize(int(end.Fd()), unix.TIOCSWINSZ, &unix.Winsize{Row: 33, Col: 101}); err != nil {
		t.Fatal(err)
	}
	tt, err := newMacTTY(terminal)
	if err != nil {
		t.Fatal(err)
	}
	// Before it is started and after.
	for _, when := range []string{"before Start", "after Start"} {
		size, err := tt.WindowSize()
		if err != nil || size.Width != 101 || size.Height != 33 {
			t.Errorf("%s: size %dx%d, %v; want 101x33", when, size.Width, size.Height, err)
		}
		if err := tt.Start(); err != nil {
			t.Fatal(err)
		}
	}
	tt.Stop()
}

func TestMacTTYRefusesWhatIsNoTerminal(t *testing.T) {
	file := t.TempDir() + "/plain"
	if err := os.WriteFile(file, nil, 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := newMacTTY(file); err == nil {
		t.Errorf("a plain file was taken for a terminal")
	}
	if _, err := newMacTTY(t.TempDir() + "/missing"); err == nil {
		t.Errorf("a missing device was taken for a terminal")
	}
}
