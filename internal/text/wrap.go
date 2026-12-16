// Part of go-commander.

package text

import "strings"

// Wrap breaks s into lines of at most width columns, for a block of text such
// as the message of a dialog.
//
// Lines are broken at blanks, and runs of blanks count as one. A word that is
// wider than a line (a long path, say) is broken inside. A newline in s always
// starts a new line, so an empty line stays an empty line; the result has at
// least one line. Each line is made safe to draw (see Clean).
//
// A width below one is taken as one. A double-width character on a width of
// one gets a line of its own, which is then two columns wide.
func Wrap(s string, width int) []string {
	width = max(width, 1)
	var lines []string
	for _, paragraph := range strings.Split(s, "\n") {
		first := len(lines)
		line, lineWidth := "", 0
		for _, word := range strings.Fields(paragraph) {
			word = Clean(word)
			w := Width(word)
			if lineWidth > 0 && lineWidth+1+w <= width {
				line += " " + word
				lineWidth += 1 + w
				continue
			}
			if lineWidth > 0 {
				lines = append(lines, line)
			}
			for ; w > width; w = Width(word) {
				head, _ := take(word, width)
				if head == "" {
					head, _, _ = NextCluster(word) // wider than a whole line
				}
				lines = append(lines, head)
				word = word[len(head):]
			}
			line, lineWidth = word, w
		}
		if lineWidth > 0 || len(lines) == first {
			lines = append(lines, line)
		}
	}
	return lines
}
