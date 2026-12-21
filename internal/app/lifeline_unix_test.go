// Part of go-commander.
// SPDX-License-Identifier: GPL-3.0-or-later

//go:build unix

package app

import (
	"errors"
	"os"
	"os/signal"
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

// lending is a screen on which handing the terminal over and taking it back
// take as long as the test wants, so that a signal can come in the middle.
type lending struct {
	*tty.MemScreen
	suspending, resuming chan struct{} // closed when the call has begun
	goOn                 chan struct{} // each of the two calls waits for it
}

func (l *lending) Suspend() error {
	close(l.suspending)
	<-l.goOn
	return l.MemScreen.Suspend()
}

func (l *lending) Resume() error {
	close(l.resuming)
	<-l.goOn
	return l.MemScreen.Resume()
}

// The keys send signals for as long as the terminal is not raw: not only
// while the other program runs, but from the moment the terminal is handed
// over until it has been taken back. A Ctrl-C that ended the pager must not
// end gocmd because it arrived a moment after the pager was gone.
func TestKeyboardSignalsWhileTheTerminalChangesHands(t *testing.T) {
	w := newWorld(t, 80, 12)
	scr := &lending{
		MemScreen:  w.scr,
		suspending: make(chan struct{}), resuming: make(chan struct{}),
		goOn: make(chan struct{}),
	}
	var letGo sync.Once
	t.Cleanup(func() { letGo.Do(func() { close(scr.goOn) }) })
	ended := &exits{codes: make(chan int, 1)}
	sys := w.system()
	sys.Open = func() (tty.Screen, error) { return scr, nil }
	sys.exit = ended.exit
	w.scr.Script().Key(kDown, kDown, tty.F(3), kQuit)

	done := make(chan int, 1)
	go func() { done <- Main([]string{Name, w.left, w.right}, sys) }()

	for _, phase := range []struct {
		name  string
		begun chan struct{}
	}{{"being handed over", scr.suspending}, {"being taken back", scr.resuming}} {
		select {
		case <-phase.begun:
		case <-time.After(5 * time.Second):
			t.Fatalf("the terminal never came to be %s", phase.name)
		}
		for _, sig := range []syscall.Signal{syscall.SIGINT, syscall.SIGQUIT} {
			syscall.Kill(os.Getpid(), sig)
		}
		if code, ok := ended.within(t, 300*time.Millisecond); ok {
			t.Fatalf("gocmd ended with %d on a signal from the keyboard while the terminal was %s", code, phase.name)
		}
		scr.goOn <- struct{}{}
	}
	if code := <-done; code != 0 {
		t.Errorf("exit code %d", code)
	}

	// Once the terminal is ours again, the signals end the program as before.
	// (That is what TestSignalGivesTheTerminalBack is about.)
}

// A terminal that takes no more output must not keep a killed program alive:
// giving the terminal back is tried, but not for ever.
func TestSignalEndsTheProgramEvenIfTheTerminalIsStuck(t *testing.T) {
	shortLimit(t)
	w := newWorld(t, 80, 12)
	waits := &waiting{MemScreen: w.scr, release: make(chan struct{}), sitting: make(chan struct{})}
	forEver := make(chan struct{})
	ended := &exits{codes: make(chan int, 1)}
	sys := w.system()
	sys.Open = func() (tty.Screen, error) { return stuck{waits, forEver}, nil }
	sys.exit = ended.exit

	done := make(chan int, 1)
	go func() { done <- Main([]string{Name, w.left, w.right}, sys) }()
	<-waits.sitting

	syscall.Kill(os.Getpid(), syscall.SIGTERM)
	code, ok := ended.within(t, 2*time.Second)
	if !ok {
		t.Errorf("the program did not end: it waits for a terminal that takes nothing")
	} else if code != 128+int(syscall.SIGTERM) {
		t.Errorf("exit code %d", code)
	}
	close(forEver) // a real exit would have ended it all
	close(waits.release)
	<-done
}

// slowFini is a screen that takes its time to be given back.
type slowFini struct {
	*tty.MemScreen
	began chan struct{} // closed when Fini is first called
	goOn  chan struct{} // Fini waits for it to be closed
	once  sync.Once
}

func (s *slowFini) Fini() {
	s.once.Do(func() { close(s.began) })
	<-s.goOn
}

// Quitting gives the terminal back, and that takes a moment. A signal that
// comes in that moment must not end the program with the terminal half
// given back: the signals are watched until the terminal is back.
func TestSignalWhileQuitting(t *testing.T) {
	// Without anyone watching, the signal would end the test itself.
	guard := make(chan os.Signal, 1)
	signal.Notify(guard, syscall.SIGTERM)
	defer signal.Stop(guard)

	w := newWorld(t, 80, 12)
	scr := &slowFini{MemScreen: w.scr, began: make(chan struct{}), goOn: make(chan struct{})}
	ended := &exits{codes: make(chan int, 1)}
	sys := w.system()
	sys.Open = func() (tty.Screen, error) { return scr, nil }
	sys.exit = ended.exit
	w.scr.Script().Key(kQuit)

	done := make(chan int, 1)
	go func() { done <- Main([]string{Name, w.left, w.right}, sys) }()
	select {
	case <-scr.began:
	case <-time.After(5 * time.Second):
		t.Fatalf("the program never came to give the terminal back")
	}

	syscall.Kill(os.Getpid(), syscall.SIGTERM)
	time.Sleep(100 * time.Millisecond) // the signal is on its way to whoever watches
	close(scr.goOn)
	if code, ok := ended.within(t, 2*time.Second); !ok {
		t.Errorf("a signal that came while the terminal was being given back was not seen by the program")
	} else if code != 128+int(syscall.SIGTERM) {
		t.Errorf("exit code %d", code)
	}
	<-done
}

// If the terminal could not be handed over, it is still ours, and a signal
// ends the program as it does at any other time.
func TestSignalsAreOursAgainAfterAFailedHandOver(t *testing.T) {
	w := newWorld(t, 80, 14)
	ended := &exits{codes: make(chan int, 1)}
	sys := w.system()
	sys.Open = func() (tty.Screen, error) {
		return unwilling{MemScreen: w.scr, suspend: errors.New("the terminal says no")}, nil
	}
	sys.exit = ended.exit
	sitting, release := make(chan struct{}), make(chan struct{})
	w.scr.Script().Key(kDown, kDown, tty.F(3), kEnter).
		Do(func() { close(sitting); <-release }).
		Key(kQuit)

	done := make(chan int, 1)
	go func() { done <- Main([]string{Name, w.left, w.right}, sys) }()
	<-sitting
	syscall.Kill(os.Getpid(), syscall.SIGINT)
	if code, ok := ended.within(t, 2*time.Second); !ok {
		t.Errorf("Ctrl-C no longer ends the program after the terminal could not be handed over")
	} else if code != 128+int(syscall.SIGINT) {
		t.Errorf("exit code %d", code)
	}
	close(release)
	<-done
}
