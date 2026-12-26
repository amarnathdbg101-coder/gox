package strx

import (
	"strings"
)

// StripHTML strips HTML tags from input string for XSS protection and plain text extraction.
func StripHTML(input string) string {
	var buf strings.Builder
	buf.Grow(len(input))

	inTag := false
	for i := 0; i < len(input); i++ {
		c := input[i]
		switch c {
		case '<':
			inTag = true
		case '>':
			inTag = false
		default:
			if !inTag {
				buf.WriteByte(c)
			}
		}
	}
	return strings.TrimSpace(buf.String())
}
