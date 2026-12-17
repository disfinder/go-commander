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
// So this device never waits for long: a read gives up after a tenth of a
// second and is started again, and handing over the terminal waits for the
// read that is under way to give up. After that nothing of ours is listening.
type macTTY struct {
	device string
	file   *os.File
	fd     int
	saved  *term.State
	resize chan os.Signal

	// released is set while the terminal is not ours to read from. reading
	// is held for as long as a read is in the kernel.
	released atomic.Bool
	reading  sync.Mutex
}

// readNap is how long a read waits for a key before it gives up. The unit of
// the terminal's timer is a tenth of a second.
const (
	readNapTenths = 1
	readNap       = readNapTenths * 100 * time.Millisecond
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
	return &macTTY{device: device, fd: -1}, nil
}

// Start implements tcell's Tty: it takes the terminal and puts it into raw
// mode.
func (t *macTTY) Start() error {
	if t.file != nil {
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
		tio.Cc[unix.VMIN], tio.Cc[unix.VTIME] = 0, readNapTenths
		err = unix.IoctlSetTermios(fd, unix.TIOCSETA, tio)
	}
	if err == nil {
		// What was typed while someone else had the terminal is not for us.
		err = unix.IoctlSetPointerInt(fd, unix.TIOCFLUSH, unix.TCIFLUSH)
	}
	if err != nil {
		term.Restore(fd, saved)
		f.Close()
		return err
	}
	t.file, t.fd, t.saved = f, fd, saved
	t.released.Store(false)
	return nil
}

// release makes sure that no read of ours is waiting on the terminal, now or
// later, until Start is called again.
func (t *macTTY) release() {
	t.released.Store(true)
	t.reading.Lock() // the read that is under way gives up within readNap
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
	if t.file == nil {
		return nil
	}
	t.release()
	t.NotifyResize(nil)
	err := term.Restore(t.fd, t.saved)
	t.file.Close()
	t.file, t.fd = nil, -1
	return err
}

// Close implements tcell's Tty.
func (t *macTTY) Close() error { return t.Stop() }

// Read implements tcell's Tty. It returns when keys have arrived, or without
// any when the terminal has been released.
func (t *macTTY) Read(b []byte) (int, error) {
	hasty := 0 // reads in a row that came back empty-handed at once
	for {
		t.reading.Lock()
		if t.released.Load() {
			t.reading.Unlock()
			return 0, nil
		}
		began := time.Now()
		n, err := unix.Read(t.fd, b)
		t.reading.Unlock()

		switch {
		case n > 0:
			return n, nil
		case errors.Is(err, unix.EINTR), errors.Is(err, unix.EAGAIN):
			continue
		case err != nil:
			return 0, err
		}
		// Nothing: either the nap is over, or the terminal is gone, which
		// reads as nothing too, but without the nap.
		if time.Since(began) >= readNap/4 {
			hasty = 0
		} else if hasty++; hasty == 8 {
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
