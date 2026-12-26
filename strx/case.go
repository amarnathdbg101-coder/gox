package strx

import (
	"strings"
	"unicode"
)

// ToSnakeCase converts string into snake_case (e.g. "UserID" -> "user_id").
func ToSnakeCase(s string) string {
	return convertCase(s, '_')
}

// ToKebabCase converts string into kebab-case (e.g. "UserID" -> "user-id").
func ToKebabCase(s string) string {
	return convertCase(s, '-')
}

// ToCamelCase converts string into camelCase (e.g. "user_id" -> "userId").
func ToCamelCase(s string) string {
	words := splitWords(s)
	if len(words) == 0 {
		return ""
	}
	var buf strings.Builder
	buf.WriteString(strings.ToLower(words[0]))
	for _, w := range words[1:] {
		if len(w) > 0 {
			buf.WriteString(strings.ToUpper(w[:1]) + strings.ToLower(w[1:]))
		}
	}
	return buf.String()
}

// ToPascalCase converts string into PascalCase (e.g. "user_id" -> "UserId").
func ToPascalCase(s string) string {
	words := splitWords(s)
	var buf strings.Builder
	for _, w := range words {
		if len(w) > 0 {
			buf.WriteString(strings.ToUpper(w[:1]) + strings.ToLower(w[1:]))
		}
	}
	return buf.String()
}

func convertCase(s string, delimiter rune) string {
	words := splitWords(s)
	if len(words) == 0 {
		return ""
	}
	var lowerWords []string
	for _, w := range words {
		lowerWords = append(lowerWords, strings.ToLower(w))
	}
	return strings.Join(lowerWords, string(delimiter))
}

func splitWords(s string) []string {
	var words []string
	var current strings.Builder

	runes := []rune(s)
	for i := 0; i < len(runes); i++ {
		r := runes[i]
		if unicode.IsLetter(r) || unicode.IsDigit(r) {
			if i > 0 && unicode.IsUpper(r) {
				prev := runes[i-1]
				if unicode.IsLower(prev) || (i+1 < len(runes) && unicode.IsLower(runes[i+1])) {
					if current.Len() > 0 {
						words = append(words, current.String())
						current.Reset()
					}
				}
			}
			current.WriteRune(r)
		} else {
			if current.Len() > 0 {
				words = append(words, current.String())
				current.Reset()
			}
		}
	}
	if current.Len() > 0 {
		words = append(words, current.String())
	}
	return words
}
