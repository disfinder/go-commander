// Part of go-commander.
// SPDX-License-Identifier: GPL-3.0-or-later

package format

import (
	"math"
	"math/rand/v2"
	"testing"
	"time"
)

func TestSize(t *testing.T) {
	const k = 1024
	tests := []struct {
		n    int64
		want string
	}{
		{0, "0"},
		{1, "1"},
		{999, "999"},
		{1000, "1.0K"}, // four digits would not fit the column
		{1023, "1.0K"},
		{1024, "1.0K"},
		{1536, "1.5K"},
		{10188, "9.9K"}, // 9.949K
		{10240, "10K"},
		{15 * k, "15K"},
		{999 * k, "999K"},
		{1023 * k, "1.0M"}, // "1023K" would be five characters
		{k * k, "1.0M"},
		{5 * k * k * k, "5.0G"},
		{1 << 40, "1.0T"},
		{1 << 50, "1.0P"},
		{math.MaxInt64, "8.0E"},
		{-1, "?"},
	}
	for _, tt := range tests {
		if got := Size(tt.n); got != tt.want {
			t.Errorf("Size(%d) = %q, want %q", tt.n, got, tt.want)
		}
	}
}

func TestSizeNeverWiderThanFourColumns(t *testing.T) {
	r := rand.New(rand.NewPCG(1, 2))
	for i := 0; i < 200000; i++ {
		n := r.Int64() >> r.IntN(63)
		if got := Size(n); len(got) > SizeWidth || got == "" {
			t.Fatalf("Size(%d) = %q, wider than %d", n, got, SizeWidth)
		}
	}
}

func TestBytes(t *testing.T) {
	tests := []struct {
		n    int64
		want string
	}{
		{0, "0 bytes"},
		{1, "1 byte"},
		{2, "2 bytes"},
		{999, "999 bytes"},
		{1000, "1,000 bytes"},
		{12345, "12,345 bytes"},
		{1234567, "1,234,567 bytes"},
		{100000, "100,000 bytes"},
		{math.MaxInt64, "9,223,372,036,854,775,807 bytes"},
		{-5, "? bytes"},
	}
	for _, tt := range tests {
		if got := Bytes(tt.n); got != tt.want {
			t.Errorf("Bytes(%d) = %q, want %q", tt.n, got, tt.want)
		}
	}
}

func TestDateAndTime(t *testing.T) {
	at := time.Date(2026, time.March, 7, 9, 5, 59, 0, time.Local)
	if got := DateTime(at); got != "2026-03-07 09:05" {
		t.Errorf("DateTime = %q", got)
	}
	if got := Date(at); got != "2026-03-07" {
		t.Errorf("Date = %q", got)
	}
	if len(DateTime(at)) != DateTimeWidth || len(Date(at)) != DateWidth {
		t.Errorf("the width constants do not match the output")
	}

	// Times are shown in local time, whatever zone the value carries.
	if got := DateTime(at.UTC()); got != "2026-03-07 09:05" {
		t.Errorf("DateTime of the same instant in UTC = %q", got)
	}

	// A file without a time stamp shows nothing rather than year 1.
	if DateTime(time.Time{}) != "" || Date(time.Time{}) != "" {
		t.Errorf("the zero time must format as an empty string")
	}
}

func TestReadable(t *testing.T) {
	for n, want := range map[int64]string{
		0:       "0 bytes",
		1:       "1 byte",
		10:      "10 bytes",
		999:     "999 bytes",
		1000:    "1.0K",
		1536:    "1.5K",
		4800000: "4.6M",
		-1:      "? bytes",
	} {
		if got := Readable(n); got != want {
			t.Errorf("Readable(%d) = %q, want %q", n, got, want)
		}
	}
}
