// Part of go-commander.
// SPDX-License-Identifier: GPL-3.0-or-later

package tty

import "time"

// DefaultEscTimeout is how long a lone Escape waits for a second key.
const DefaultEscTimeout = 500 * time.Millisecond

// escPrefix lets Escape work as a prefix key, which makes the function keys
// and Alt combinations reachable on keyboards and terminals that do not send
// them:
//
//	Esc 1 ... Esc 9   F1 ... F9
//	Esc 0             F10
//	Esc Esc           Escape
//	Esc key           Alt plus that key
//
// A lone Escape is delivered once timeout has passed without a second key.
type escPrefix struct {
	timeout time.Duration // zero switches the prefix off
	pending bool
	since   time.Time
}

// digitKey returns the function key that a digit stands for after Escape.
func digitKey(c Code) (Key, bool) {
	switch {
	case c == '0':
		return F(10), true
	case c >= '1' && c <= '9':
		return F(int(c - '0')), true
	}
	return Key{}, false
}

// feed takes the next key from the terminal. It returns the key to deliver,
// or ok == false if the key was an Escape that now waits for a second key.
func (e *escPrefix) feed(k Key, now time.Time) (out Key, ok bool) {
	// Escape typed twice in a row can reach us as one key, Alt with Escape.
	if k == Named(KeyEsc).With(Alt) {
		e.pending = false
		return Named(KeyEsc), true
	}
	if !e.pending {
		if k == Named(KeyEsc) && e.timeout > 0 {
			e.pending, e.since = true, now
			return Key{}, false
		}
		// Escape followed at once by a key reaches us as Alt plus that key.
		if k.Mod == Alt {
			if f, isDigit := digitKey(k.Code); isDigit {
				return f, true
			}
		}
		return k, true
	}

	e.pending = false
	if k == Named(KeyEsc) {
		return k, true
	}
	if k.Mod == 0 {
		if f, isDigit := digitKey(k.Code); isDigit {
			return f, true
		}
	}
	return k.With(Alt), true
}

// expire delivers a pending Escape whose waiting time is over.
func (e *escPrefix) expire(now time.Time) (out Key, ok bool) {
	if !e.pending || now.Sub(e.since) < e.timeout {
		return Key{}, false
	}
	e.pending = false
	return Named(KeyEsc), true
}

// wait returns how much longer a pending Escape may wait for a second key. It
// is zero when nothing is pending.
func (e *escPrefix) wait(now time.Time) time.Duration {
	if !e.pending {
		return 0
	}
	return max(e.timeout-now.Sub(e.since), 0)
}
