// Part of go-commander.
// SPDX-License-Identifier: GPL-3.0-or-later

package text

import "testing"

func TestNextCluster(t *testing.T) {
	tests := []struct {
		name    string
		in      string
		cluster string
		width   int
		rest    string
	}{
		{"empty", "", "", 0, ""},
		{"ascii", "abc", "a", 1, "bc"},
		{"single ascii", "a", "a", 1, ""},
		{"wide", "世界", "世", 2, "界"},
		{"base plus combining mark is one cluster", "e\u0301x", "e\u0301", 1, "x"},
		{"ascii followed by non-ascii is not split wrongly", "e\u0301", "e\u0301", 1, ""},
		{"leading zero-width cluster joins the next one", "\u200bab", "\u200ba", 1, "b"},
		{"regional indicator pair", "🇺🇸x", "🇺🇸", 2, "x"},
		{"trailing zero-width cluster", "\u200b", "\u200b", 0, ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			cluster, width, rest := NextCluster(tt.in)
			if cluster != tt.cluster || width != tt.width || rest != tt.rest {
				t.Errorf("NextCluster(%q) = (%q, %d, %q), want (%q, %d, %q)",
					tt.in, cluster, width, rest, tt.cluster, tt.width, tt.rest)
			}
		})
	}
}

func TestWidth(t *testing.T) {
	tests := []struct {
		in   string
		want int
	}{
		{"", 0},
		{"abc", 3},
		{"世界", 4},
		{"e\u0301x", 2},
		{"a世b", 4},
	}
	for _, tt := range tests {
		if got := Width(tt.in); got != tt.want {
			t.Errorf("Width(%q) = %d, want %d", tt.in, got, tt.want)
		}
	}
}
