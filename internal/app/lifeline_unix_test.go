// Part of go-commander.
// SPDX-License-Identifier: GPL-3.0-or-later

//go:build unix

package app

import (
	"os"
	"sync"
	"syscall"
	"testing"
	"time"

	"github.com/disfinder/go-commander/internal/tty"
)

// waiting is a screen on which waiting for a key takes until the test lets
// go, like a terminal at which nobody types.
type waiting struct {
	*tty.MemScreen
	release chan struct{}
	sitting chan struct{} // closed when the program first waits for a key
	once    sync.Once
	mu      sync.Mutex
	finis   int
}

func (w *waiting) PollEvent(block bool) tty.Event {
	if block {
		w.once.Do(func() { close(w.sitting) })
		<-w.release
	}
	return nil
}

func (w *waiting) Fini() {
	w.mu.Lock()
	w.finis++
	w.mu.Unlock()
}

func (w *waiting) finished() int {
	w.mu.Lock()
	defer w.mu.Unlock()
	return w.finis
}

// exits records the exit codes the program asked to end with.
type exits struct{ codes chan int }

func (e *exits) exit(code int) { e.codes <- code }

func (e *exits) within(t *testing.T, limit time.Duration) (code int, ok bool) {
	t.Helper()
	select {
	case code := <-e.codes:
		return code, true
	case <-time.After(limit):
		return 0, false
	}
}

// A program that is killed must give the terminal back before it goes.
func TestSignalGivesTheTerminalBack(t *testing.T) {
	for _, sig := range []syscall.Signal{syscall.SIGTERM, syscall.SIGHUP, syscall.SIGINT, syscall.SIGQUIT} {
		w := newWorld(t, 80, 12)
		scr := &waiting{MemScreen: w.scr, release: make(chan struct{}), sitting: make(chan struct{})}
		ended := &exits{codes: make(chan int, 1)}
		sys := w.system()
		sys.Open = func() (tty.Screen, error) { return scr, nil }
		sys.exit = ended.exit

		done := make(chan int, 1)
		go func() { done <- Main([]string{Name, w.left, w.right}, sys) }()
		select {
		case <-scr.sitting:
		case <-time.After(5 * time.Second):
			t.Fatalf("%v: the program never came to wait at its screen", sig)
		}

		if err := syscall.Kill(os.Getpid(), sig); err != nil {
			t.Fatal(err)
		}
		code, ok := ended.within(t, 2*time.Second)
		if !ok {
			t.Fatalf("%v: the program did not end", sig)
		}
		if want := 128 + int(sig); code != want {
			t.Errorf("%v: exit code %d, want %d", sig, code, want)
		}
		if scr.finished() != 1 {
			t.Errorf("%v: the terminal was given back %d times before the exit, want once", sig, scr.finished())
		}
		close(scr.release) // a real exit would have ended it all
		<-done
	}
}

// While another program has the terminal, Ctrl-C and Ctrl-\ are for that
// program. They reach gocmd as well, which must stay.
func TestKeyboardSignalsWhileAnotherProgramRuns(t *testing.T) {
	w := newWorld(t, 80, 12)
	ended := &exits{codes: make(chan int, 1)}
	sys := w.system()
	sys.exit = ended.exit
	running, finish := make(chan struct{}), make(chan struct{})
	sys.Run = func(argv []string) error {
		close(running)
		<-finish
		return nil
	}
	w.scr.Script().Key(kDown, kDown, tty.F(3), kQuit)

	done := make(chan int, 1)
	go func() { done <- Main([]string{Name, w.left, w.right}, sys) }()
	<-running

	for _, sig := range []syscall.Signal{syscall.SIGINT, syscall.SIGQUIT} {
		syscall.Kill(os.Getpid(), sig)
	}
	if code, ok := ended.within(t, 300*time.Millisecond); ok {
		t.Fatalf("gocmd ended with %d on a signal meant for the program it runs", code)
	}
	close(finish)
	if code := <-done; code != 0 {
		t.Errorf("exit code %d", code)
	}
	if w.scr.Finis != 1 {
		t.Errorf("Fini ran %d times, want once, at the end", w.scr.Finis)
	}
}
