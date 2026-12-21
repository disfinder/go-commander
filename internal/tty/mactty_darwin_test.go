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

// drain calls Drain, which must not take long.
func drain(t *testing.T, tt *macTTY) {
	t.Helper()
	done := make(chan error, 1)
	go func() { done <- tt.Drain() }()
	select {
	case err := <-done:
		if err != nil {
			t.Fatal(err)
		}
	case <-time.After(2 * time.Second):
		t.Fatalf("Drain did not come back: a read is still waiting on the terminal")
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

	// Whoever waits for the viewer to come up waits for Drain, so it must
	// be quick: it must not wait for a read to give up by itself. It is
	// tried three times and the quickest counts, because a busy machine can
	// hold up any one try.
	quickest := time.Hour
	for range 3 {
		if err := tt.Start(); err != nil { // lets it read again
			t.Fatal(err)
		}
		done := readInBackground(tt)
		time.Sleep(50 * time.Millisecond) // let it get into the kernel
		began := time.Now()
		drain(t, tt)
		quickest = min(quickest, time.Since(began))
		if r := within(t, time.Second, done, "after Drain"); r.data != "" || r.err != nil {
			t.Errorf("the read that was waiting came back with %q, %v; want nothing", r.data, r.err)
		}
	}
	if quickest > 30*time.Millisecond {
		t.Errorf("Drain took %v at best", quickest)
	}
	// A read that starts now does not touch the terminal at all.
	if r := within(t, time.Second, readInBackground(tt), "a read after Drain"); r.data != "" || r.err != nil {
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

// A key that is typed while the terminal is being handed over is for the
// program that gets the terminal. A read of ours that was waiting at that
// moment must not take it: an editor that misses its first key does
// something else than what was typed.
func TestMacTTYKeysTypedDuringTheHandOverAreLeftAlone(t *testing.T) {
	keyboard, terminal := openPTY(t)
	// The shell that started us has the terminal open all the time, and so
	// has the program that gets it next. (A terminal that nobody has open
	// any more forgets what was typed.)
	other, err := os.OpenFile(terminal, os.O_RDWR|unix.O_NOCTTY, 0)
	if err != nil {
		t.Fatal(err)
	}
	defer other.Close()
	tt := startTTY(t, terminal)

	done := readInBackground(tt)
	time.Sleep(20 * time.Millisecond) // the read is waiting for a key now
	drained := make(chan struct{})
	go func() {
		tt.Drain()
		close(drained)
	}()
	time.Sleep(10 * time.Millisecond) // the hand-over has begun
	typeKeys(t, keyboard, "i")
	select {
	case <-drained:
	case <-time.After(2 * time.Second):
		t.Fatalf("Drain did not come back")
	}
	if r := within(t, 200*time.Millisecond, done, "after Drain"); r.data != "" || r.err != nil {
		t.Errorf("the read that was waiting took %q, %v; the key was not for us", r.data, r.err)
	}
	if err := tt.Stop(); err != nil {
		t.Fatal(err)
	}

	// The next program reads lines, so the line is ended for it.
	typeKeys(t, keyboard, "\n")
	line := make(chan string, 1)
	go func() {
		buf := make([]byte, 64)
		n, _ := other.Read(buf)
		line <- string(buf[:n])
	}()
	select {
	case got := <-line:
		if got != "i\n" {
			t.Errorf("the next program read %q, want the key that was typed during the hand-over and the end of the line", got)
		}
	case <-time.After(2 * time.Second):
		t.Errorf("the next program got nothing")
	}
}

// The narrowest case: the terminal has been released, and it is a key, not
// the release, that ends the wait of the read. The read must not take the
// key even then.
func TestMacTTYAKeyThatEndsTheWaitAfterTheReleaseIsLeftAlone(t *testing.T) {
	keyboard, terminal := openPTY(t)
	other, err := os.OpenFile(terminal, os.O_RDWR|unix.O_NOCTTY, 0)
	if err != nil {
		t.Fatal(err)
	}
	defer other.Close()
	tt := startTTY(t, terminal)

	done := readInBackground(tt)
	time.Sleep(20 * time.Millisecond)
	tt.released.Store(true) // released, but nobody has woken the read yet
	typeKeys(t, keyboard, "i")
	if r := within(t, 500*time.Millisecond, done, "after the key"); r.data != "" || r.err != nil {
		t.Errorf("the read took %q, %v; the terminal was no longer ours", r.data, r.err)
	}
	if err := tt.Stop(); err != nil {
		t.Fatal(err)
	}
	typeKeys(t, keyboard, "\n")
	line := make(chan string, 1)
	go func() {
		buf := make([]byte, 64)
		n, _ := other.Read(buf)
		line <- string(buf[:n])
	}()
	select {
	case got := <-line:
		if got != "i\n" {
			t.Errorf("the next program read %q, want the key and the end of the line", got)
		}
	case <-time.After(2 * time.Second):
		t.Errorf("the next program got nothing")
	}
}

// The device must never be left waiting inside a read, because such a read
// cannot be called off. Should the terminal turn out to have nothing after
// all, the read comes back with nothing.
func TestMacTTYNeverWaitsInARead(t *testing.T) {
	_, terminal := openPTY(t)
	tt := startTTY(t, terminal)
	done := make(chan readResult, 1)
	go func() {
		buf := make([]byte, 8)
		n, err := tt.take(buf)
		done <- readResult{string(buf[:n]), err}
	}()
	select {
	case r := <-done:
		if r.data != "" {
			t.Errorf("read %q from a terminal at which nothing was typed", r.data)
		}
	case <-time.After(500 * time.Millisecond):
		t.Fatalf("a read of a terminal that has nothing waits for a key")
	}
}

// A device that is told to let go while nobody reads must not stay "woken":
// after the next Start it waits for keys as before, and does not spin.
func TestMacTTYWaitsAgainAfterAReleaseThatWokeNobody(t *testing.T) {
	keyboard, terminal := openPTY(t)
	tt := startTTY(t, terminal)
	drain(t, tt) // no read is waiting
	drain(t, tt)
	if err := tt.Start(); err != nil { // without a Stop in between
		t.Fatal(err)
	}
	done := readInBackground(tt)
	select {
	case r := <-done:
		t.Fatalf("a read came back with %q, %v although nothing was typed", r.data, r.err)
	case <-time.After(150 * time.Millisecond):
	}
	// What woke nobody must be used up by now. Left in the pipe, it would
	// end every wait at once, and the read would wait by going in circles.
	const howMuchIsThere = 0x4004667f // FIONREAD, which the system package does not name for macOS
	if left, err := unix.IoctlGetInt(tt.wakeR, howMuchIsThere); err != nil || left != 0 {
		t.Errorf("%d wake-up calls are still in the pipe (%v): the read is spinning", left, err)
	}
	typeKeys(t, keyboard, "k")
	if r := within(t, time.Second, done, "after a key"); r.data != "k" || r.err != nil {
		t.Errorf("read %q, %v; want the key", r.data, r.err)
	}
}

// Keys that were typed while another program had the terminal, and that it
// left unread, are not for us.
func TestMacTTYForgetsWhatWasTypedForSomeoneElse(t *testing.T) {
	keyboard, terminal := openPTY(t)
	other, err := os.OpenFile(terminal, os.O_RDWR|unix.O_NOCTTY, 0)
	if err != nil {
		t.Fatal(err)
	}
	defer other.Close()

	typeKeys(t, keyboard, "left over\n")
	tt := startTTY(t, terminal)
	done := readInBackground(tt)
	select {
	case r := <-done:
		t.Fatalf("a read gave %q, %v: that was typed before the terminal was ours", r.data, r.err)
	case <-time.After(150 * time.Millisecond):
	}
	typeKeys(t, keyboard, "z")
	if r := within(t, time.Second, done, "after a key"); r.data != "z" || r.err != nil {
		t.Errorf("read %q, %v; want the key typed since", r.data, r.err)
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
	// As the shell does, someone keeps the terminal open throughout. (A
	// terminal that nobody has open any more goes back to its first state
	// all by itself, which would hide a Stop that does nothing.)
	shell, err := os.OpenFile(terminal, os.O_RDWR|unix.O_NOCTTY, 0)
	if err != nil {
		t.Fatal(err)
	}
	defer shell.Close()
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
