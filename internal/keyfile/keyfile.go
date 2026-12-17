// Part of go-commander.
// SPDX-License-Identifier: GPL-3.0-or-later

// Package keyfile reads key files: plain-text configuration files made of
// [groups] of key = value lines.
//
//	# a comment
//	[look]
//	title = My theme
//	accent = yellow;blue
//
// This is the format go-commander uses for its themes and key bindings. It is
// also the format of the skin and keymap files of Midnight Commander, so those
// files can be read too.
//
// The rules:
//
//   - A line holds a comment (it starts with "#"), a group header ("[name]"),
//     or a key and its value separated by "=". Blank lines are ignored, and so
//     is white space around a line, a key and a value.
//   - A group may be continued further down, and a key may be given again;
//     the last value counts.
//   - In a value, "\s" is a blank (use it where a value must start or end with
//     one), "\n", "\t" and "\r" are the usual control characters and "\\" is a
//     backslash. Any other backslash is kept as written.
//   - A value can be a list of pieces separated by ";". A ";" at the end adds
//     no piece, and "\;" is a ";" inside a piece.
package keyfile

import (
	"bytes"
	"fmt"
	"strconv"
	"strings"
)

// File is a key file that has been read.
type File struct {
	groups []*group
	index  map[string]*group
}

type group struct {
	name   string
	keys   []string // in the order in which they first appear
	values map[string]string
}

// Parse reads a key file. The first line that cannot be understood is an
// error, which names the line; no File is returned in that case.
func Parse(data []byte) (*File, error) {
	f := &File{index: make(map[string]*group)}
	var current *group
	for n, raw := range bytes.Split(data, []byte{'\n'}) {
		line := strings.TrimSpace(string(raw))
		if line == "" || line[0] == '#' {
			continue
		}
		fail := func(format string, args ...any) (*File, error) {
			return nil, fmt.Errorf("keyfile: line %d: %s", n+1, fmt.Sprintf(format, args...))
		}

		if line[0] == '[' {
			if !strings.HasSuffix(line, "]") {
				return fail("a group header must have the form [name], got %q", line)
			}
			name := strings.TrimSpace(line[1 : len(line)-1])
			if name == "" || strings.ContainsAny(name, "[]") {
				return fail("bad group name in %q", line)
			}
			current = f.group(name)
			continue
		}

		key, value, found := strings.Cut(line, "=")
		key = strings.TrimSpace(key)
		switch {
		case !found:
			return fail("expected a comment, a [group] or key = value, got %q", line)
		case key == "":
			return fail("the key is missing in %q", line)
		case current == nil:
			return fail("key %q stands before the first [group]", key)
		}
		if _, seen := current.values[key]; !seen {
			current.keys = append(current.keys, key)
		}
		current.values[key] = strings.TrimSpace(value)
	}
	return f, nil
}

// group returns the group with the given name, starting it if it is new.
func (f *File) group(name string) *group {
	g := f.index[name]
	if g == nil {
		g = &group{name: name, values: make(map[string]string)}
		f.groups = append(f.groups, g)
		f.index[name] = g
	}
	return g
}

// raw returns the value of a key as it is written in the file.
func (f *File) raw(group, key string) (string, bool) {
	if f == nil {
		return "", false
	}
	g := f.index[group]
	if g == nil {
		return "", false
	}
	v, ok := g.values[key]
	return v, ok
}

// Groups returns the names of the groups, in file order.
func (f *File) Groups() []string {
	if f == nil {
		return nil
	}
	names := make([]string, len(f.groups))
	for i, g := range f.groups {
		names[i] = g.name
	}
	return names
}

// Keys returns the keys of a group, in file order, or nil if there is no such
// group.
func (f *File) Keys(group string) []string {
	if f == nil || f.index[group] == nil {
		return nil
	}
	return append([]string(nil), f.index[group].keys...)
}

// Has reports whether a group has a key.
func (f *File) Has(group, key string) bool {
	_, ok := f.raw(group, key)
	return ok
}

// String returns the value of a key. ok is false if the key is missing.
func (f *File) String(group, key string) (value string, ok bool) {
	v, ok := f.raw(group, key)
	return unescape(v, false), ok
}

// List returns the value of a key as a list of pieces. ok is false, and the
// list nil, if the key is missing. White space around a piece is dropped.
func (f *File) List(group, key string) (pieces []string, ok bool) {
	v, ok := f.raw(group, key)
	if !ok {
		return nil, false
	}
	pieces = []string{}
	start := 0
	for i := 0; i < len(v); i++ {
		switch v[i] {
		case '\\':
			i++ // whatever follows a backslash is not a separator
		case ';':
			pieces = append(pieces, unescape(strings.TrimSpace(v[start:i]), true))
			start = i + 1
		}
	}
	if rest := strings.TrimSpace(v[start:]); rest != "" {
		pieces = append(pieces, unescape(rest, true))
	}
	return pieces, true
}

// Bool returns the value of a key as a truth value: true, yes, on and 1, or
// false, no, off and 0, in any case. ok is false if the key is missing or
// holds something else.
func (f *File) Bool(group, key string) (value, ok bool) {
	v, _ := f.raw(group, key)
	switch strings.ToLower(v) {
	case "true", "yes", "on", "1":
		return true, true
	case "false", "no", "off", "0":
		return false, true
	}
	return false, false
}

// Int returns the value of a key as a whole number. ok is false if the key is
// missing or does not hold a number.
func (f *File) Int(group, key string) (value int, ok bool) {
	v, found := f.raw(group, key)
	if !found {
		return 0, false
	}
	n, err := strconv.Atoi(v)
	return n, err == nil
}

// unescape resolves the escape sequences of a value. inList says whether "\;"
// stands for a semicolon, as it does inside a piece of a list.
func unescape(s string, inList bool) string {
	if !strings.Contains(s, `\`) {
		return s
	}
	var b strings.Builder
	for i := 0; i < len(s); i++ {
		if s[i] != '\\' || i+1 == len(s) {
			b.WriteByte(s[i])
			continue
		}
		i++
		switch c := s[i]; {
		case c == 's':
			b.WriteByte(' ')
		case c == 'n':
			b.WriteByte('\n')
		case c == 't':
			b.WriteByte('\t')
		case c == 'r':
			b.WriteByte('\r')
		case c == '\\':
			b.WriteByte('\\')
		case c == ';' && inList:
			b.WriteByte(';')
		default:
			b.WriteByte('\\')
			b.WriteByte(c)
		}
	}
	return b.String()
}
