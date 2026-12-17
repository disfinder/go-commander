// Part of go-commander.
// SPDX-License-Identifier: GPL-3.0-or-later

// Package format turns file sizes and times into the short texts shown on the
// screen.
package format

import (
	"strconv"
	"strings"
	"time"
)

// Column widths of the texts this package produces.
const (
	SizeWidth     = 4  // the widest result of Size
	DateWidth     = 10 // the width of Date
	DateTimeWidth = 16 // the width of DateTime
)

// Size returns a file size in a form short enough for a narrow column: the
// plain number of bytes up to 999, and above that a number with a unit, with
// one decimal below ten: "1.5K", "10K", "999K", "1.0M". The units are powers
// of 1024. The result is never wider than SizeWidth.
func Size(n int64) string {
	if n < 0 {
		return "?"
	}
	if n < 1000 {
		return strconv.FormatInt(n, 10)
	}
	v := float64(n)
	for _, unit := range "KMGTPE" {
		v /= 1024
		// The limits are where rounding would add a digit: 9.95 would be
		// written "10.0", and 999.5 "1000".
		if v < 9.95 {
			return strconv.FormatFloat(v, 'f', 1, 64) + string(unit)
		}
		if v < 999.5 {
			return strconv.FormatFloat(v, 'f', 0, 64) + string(unit)
		}
	}
	return "?" // not reached: the largest int64 is "8.0E"
}

// Bytes returns an exact file size with its digits in groups of three:
// "12,345 bytes".
func Bytes(n int64) string {
	switch {
	case n < 0:
		return "? bytes"
	case n == 1:
		return "1 byte"
	}
	digits := strconv.FormatInt(n, 10)
	var b strings.Builder
	for i := 0; i < len(digits); i++ {
		if i > 0 && (len(digits)-i)%3 == 0 {
			b.WriteByte(',')
		}
		b.WriteByte(digits[i])
	}
	return b.String() + " bytes"
}

// Readable returns a file size for a sentence: short like Size, but with the
// word "bytes" where a bare number would not say what it counts.
func Readable(n int64) string {
	if n < 1000 {
		return Bytes(n)
	}
	return Size(n)
}

// DateTime returns a time to the minute, in local time: "2026-03-07 09:05".
// The zero time gives an empty string.
func DateTime(t time.Time) string {
	if t.IsZero() {
		return ""
	}
	return t.Local().Format("2006-01-02 15:04")
}

// Date returns the day of a time, in local time: "2026-03-07". The zero time
// gives an empty string.
func Date(t time.Time) string {
	if t.IsZero() {
		return ""
	}
	return t.Local().Format("2006-01-02")
}
