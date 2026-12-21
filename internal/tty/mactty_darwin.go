// Part of go-commander.
// SPDX-License-Identifier: GPL-3.0-or-later

package tty

import (
	"errors"
	"fmt"
	"io"
	"os"
	"os/signal"
	"sync"
	"sync/atomic"
	"syscall"
	"time"

	tcelltty "github.com/gdamore/tcell/v3/tty"
	"golang.org/x/sys/unix"
	"golang.org/x/term"
)

// macTTY is the terminal device that the screen reads keys from and writes to
// on macOS. It takes the place of the one that comes with tcell, for one
// reason.
//
// On macOS a read from the terminal that is waiting for a key cannot be called
// off. When the terminal is handed to another program (a pager, an editor),
// such a read stays behind, and the first key the user types for that program
// goes to it and is lost. An editor that misses its first key does something
// else than what was typed.
//
// So this device never waits in a read. It waits for one of two things to
// become readable, the terminal or a pipe of its own, and reads from the
// terminal only when there is something there. Handing over the terminal
// writes to the pipe: the wait ends at once, and nothing has been taken from
// the terminal. What is typed from that moment on stays where it is, for the
// program that gets the terminal.
type macTTY struct {
	device string
	file   *os.File
	fd     int
	saved  *term.State
	resize chan os.Signal

	// released is set while the terminal is not ours to read from. reading
	// is held for as long as a Read is at work, and by whoever changes the
	// fields above.
	released atomic.Bool
	reading  sync.Mutex

	// The pipe. A byte written to wakeW makes the Read that is waiting at
	// wakeR look at released. waking guards wakeW: it is written to by
	// those who cannot wait for a Read to end.
	wakeR  int
	waking sync.Mutex
	wakeW  int
}

// patience tells a terminal that is gone from one that is merely quiet. Both
// read as nothing. But a terminal that is there is not said to have keys
// when it has none; one that is gone is said so again at once, every time.
const (
	patience   = 20 * time.Millisecond
	hastyLimit = 8
)

// newMacTTY returns a device for the terminal with the given path, usually
// /dev/tty. The terminal is not touched until Start.
func newMacTTY(device string) (*macTTY, error) {
	f, err := os.OpenFile(device, os.O_RDWR|unix.O_NOCTTY, 0)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	if !term.IsTerminal(int(f.Fd())) {
		return nil, fmt.Errorf("%s is not a terminal", device)
	}
	return &macTTY{device: device, fd: -1, wakeR: -1, wakeW: -1}, nil
}

// newWakePipe returns a pipe whose ends are closed in programs that this one
// starts, and that never make a reader or a writer wait.
func newWakePipe() (ends [2]int, err error) {
	// The lock keeps a program from being started between the making of
	// the pipe and the marking of its ends.
	syscall.ForkLock.RLock()
	defer syscall.ForkLock.RUnlock()
	if err := unix.Pipe(ends[:]); err != nil {
		return [2]int{-1, -1}, err
	}
	for _, fd := range ends {
		unix.CloseOnExec(fd)
		if err := unix.SetNonblock(fd, true); err != nil {
			unix.Close(ends[0])
			unix.Close(ends[1])
			return [2]int{-1, -1}, err
		}
	}
	return ends, nil
}

// Start implements tcell's Tty: it takes the terminal and puts it into raw
// mode.
func (t *macTTY) Start() error {
	t.reading.Lock()
	defer t.reading.Unlock()
	if t.file != nil {
		t.released.Store(false)
		return nil
	}
	// The device is opened anew each time. tcell does the same, having
	// found that on macOS a terminal file can be left unusable once
	// another program has had the terminal.
	f, err := os.OpenFile(t.device, os.O_RDWR|unix.O_NOCTTY, 0)
	if err != nil {
		return err
	}
	fd := int(f.Fd())
	saved, err := term.MakeRaw(fd)
	if err != nil {
		f.Close()
		return err
	}
	tio, err := unix.IoctlGetTermios(fd, unix.TIOCGETA)
	if err == nil {
		// A read gives what there is and does not wait.
		tio.Cc[unix.VMIN], tio.Cc[unix.VTIME] = 0, 0
		err = unix.IoctlSetTermios(fd, unix.TIOCSETA, tio)
	}
	if err == nil {
		// What was typed while someone else had the terminal is not for us.
		err = unix.IoctlSetPointerInt(fd, unix.TIOCFLUSH, unix.TCIFLUSH)
	}
	var wake [2]int
	if err == nil {
		wake, err = newWakePipe()
	}
	if err == nil && max(fd, wake[0]) >= unix.FD_SETSIZE {
		unix.Close(wake[0])
		unix.Close(wake[1])
		err = errors.New("too many files are open to wait for the terminal")
	}
	if err != nil {
		term.Restore(fd, saved)
		f.Close()
		return err
	}
	t.file, t.fd, t.saved, t.wakeR = f, fd, saved, wake[0]
	t.waking.Lock()
	t.wakeW = wake[1]
	t.waking.Unlock()
	t.released.Store(false)
	return nil
}

// release makes sure that no read of ours is waiting on the terminal, now or
// later, until Start is called again. It takes no time: the read that is
// waiting is woken, and has taken nothing.
func (t *macTTY) release() {
	t.released.Store(true)
	t.waking.Lock()
	if t.wakeW >= 0 {
		unix.Write(t.wakeW, []byte{0}) // a pipe that is full has woken it already
	}
	t.waking.Unlock()
	t.reading.Lock() // until the read has left
	t.reading.Unlock()
}

// Drain implements tcell's Tty. tcell calls it before it hands the terminal
// over; when it returns, no read is waiting.
func (t *macTTY) Drain() error {
	t.release()
	return nil
}

// Stop implements tcell's Tty: it gives the terminal back as it was found.
func (t *macTTY) Stop() error {
	t.release()
	t.reading.Lock()
	defer t.reading.Unlock()
	if t.file == nil {
		return nil
	}
	t.NotifyResize(nil)
	err := term.Restore(t.fd, t.saved)
	t.file.Close()
	unix.Close(t.wakeR)
	t.waking.Lock()
	unix.Close(t.wakeW)
	t.wakeW = -1
	t.waking.Unlock()
	t.file, t.fd, t.wakeR = nil, -1, -1
	return err
}

// Close implements tcell's Tty.
func (t *macTTY) Close() error { return t.Stop() }

// wait waits until the terminal has something to read or the device is
// woken, and reports whether it is the terminal.
func (t *macTTY) wait() (ready bool, err error) {
	for {
		var set unix.FdSet
		set.Set(t.fd)
		set.Set(t.wakeR)
		_, err := unix.Select(max(t.fd, t.wakeR)+1, &set, nil, nil, nil)
		switch {
		case errors.Is(err, unix.EINTR):
			continue
		case err != nil:
			return false, err
		}
		if set.IsSet(t.wakeR) {
			var spent [16]byte
			unix.Read(t.wakeR, spent[:])
		}
		return set.IsSet(t.fd), nil
	}
}

// take reads what the terminal has. It does not wait: a terminal that has
// nothing gives nothing. (The terminal was said to have something, but
// another program at the same terminal may have been quicker.)
func (t *macTTY) take(b []byte) (int, error) { return unix.Read(t.fd, b) }

// Read implements tcell's Tty. It returns when keys have arrived, or without
// any when the terminal has been released.
func (t *macTTY) Read(b []byte) (int, error) {
	t.reading.Lock()
	defer t.reading.Unlock()
	hasty := 0 // times in a row the terminal had keys, it was said, and had none
	for {
		if t.released.Load() {
			return 0, nil
		}
		began := time.Now()
		ready, err := t.wait()
		if err != nil {
			return 0, err
		}
		// Woken to let go: what has been typed stays where it is.
		if t.released.Load() {
			return 0, nil
		}
		if !ready {
			continue
		}

		n, err := t.take(b)
		switch {
		case n > 0:
			return n, nil
		case errors.Is(err, unix.EINTR), errors.Is(err, unix.EAGAIN):
			continue
		case err != nil:
			return 0, err
		}
		if time.Since(began) >= patience {
			hasty = 0
		} else if hasty++; hasty == hastyLimit {
			return 0, io.EOF
		}
	}
}

// Write implements tcell's Tty.
func (t *macTTY) Write(b []byte) (int, error) {
	if t.file == nil {
		return 0, os.ErrClosed
	}
	return t.file.Write(b)
}

// WindowSize implements tcell's Tty.
func (t *macTTY) WindowSize() (tcelltty.WindowSize, error) {
	fd := t.fd
	if fd < 0 {
		f, err := os.OpenFile(t.device, os.O_RDWR|unix.O_NOCTTY, 0)
		if err != nil {
			return tcelltty.WindowSize{}, err
		}
		defer f.Close()
		fd = int(f.Fd())
	}
	ws, err := unix.IoctlGetWinsize(fd, unix.TIOCGWINSZ)
	if err != nil {
		return tcelltty.WindowSize{}, err
	}
	size := tcelltty.WindowSize{
		Width: int(ws.Col), Height: int(ws.Row),
		PixelWidth: int(ws.Xpixel), PixelHeight: int(ws.Ypixel),
	}
	// A terminal that does not know its size is taken to be the classic one.
	if size.Width == 0 {
		size.Width = 80
	}
	if size.Height == 0 {
		size.Height = 24
	}
	return size, nil
}

// NotifyResize implements tcell's Tty: from now on a value is sent on q
// whenever the terminal changes its size, or, with a nil q, no longer.
func (t *macTTY) NotifyResize(q chan<- bool) {
	if t.resize != nil {
		signal.Stop(t.resize)
		close(t.resize)
		t.resize = nil
	}
	if q == nil {
		return
	}
	signals := make(chan os.Signal, 1)
	signal.Notify(signals, syscall.SIGWINCH)
	t.resize = signals
	go func() {
		for range signals {
			select {
			case q <- true:
			default: // one is waiting already
			}
		}
	}()
}
