package strx

import (
	"strings"
	"unicode"
)

// Slug converts string into a clean, lowercased, hyphenated URL slug.
// Pure Go standard library implementation (0 dependencies).
func Slug(s string) string {
	s = strings.TrimSpace(s)
	if s == "" {
		return ""
	}

	var buf strings.Builder
	buf.Grow(len(s))

	inDash := false
	for _, r := range s {
		switch {
		case unicode.IsLetter(r) || unicode.IsDigit(r):
			buf.WriteRune(unicode.ToLower(r))
			inDash = false
		case unicode.IsSpace(r) || r == '-' || r == '_' || r == '.' || r == '/' || r == '\\' || r == ':':
			if !inDash && buf.Len() > 0 {
				buf.WriteByte('-')
				inDash = true
			}
		}
	}

	res := strings.TrimRight(buf.String(), "-")
	return res
}

// Truncate safely truncates string to maxRunes without splitting multi-byte UTF-8 runes (Hindi, Emoji, etc.).
func Truncate(s string, maxRunes int, ellipsis ...string) string {
	if maxRunes <= 0 {
		return ""
	}
	s = strings.TrimSpace(s)

	runes := []rune(s)
	if len(runes) <= maxRunes {
		return s
	}

	suf := "..."
	if len(ellipsis) > 0 {
		suf = ellipsis[0]
	}

	return string(runes[:maxRunes]) + suf
}
