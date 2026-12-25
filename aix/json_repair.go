package aix

import (
	"bytes"
	"encoding/json"
	"strings"
	"sync"
)

var jsonBufPool = sync.Pool{
	New: func() any {
		return new(bytes.Buffer)
	},
}

// RepairJSON cleans common LLM JSON formatting issues:
// - Strips ```json ... ``` markdown code fences and surrounding prose
// - Removes trailing commas before } or ]
// - Balances unclosed strings, brackets, and braces from truncated outputs
func RepairJSON(raw string) (string, error) {
	s := strings.TrimSpace(raw)
	if s == "" {
		return "", ErrInvalidJSON
	}

	// Strip markdown code fences if present.
	if idx := strings.Index(s, "```"); idx >= 0 {
		after := s[idx+3:]
		if nl := strings.IndexByte(after, '\n'); nl >= 0 {
			after = after[nl+1:]
		}
		if end := strings.LastIndex(after, "```"); end >= 0 {
			s = strings.TrimSpace(after[:end])
		} else {
			s = strings.TrimSpace(after)
		}
	}

	// Trim leading prose before first '{' or '['.
	startObj := strings.IndexByte(s, '{')
	startArr := strings.IndexByte(s, '[')
	start := -1
	if startObj >= 0 && startArr >= 0 {
		start = min(startObj, startArr)
	} else if startObj >= 0 {
		start = startObj
	} else if startArr >= 0 {
		start = startArr
	}
	if start < 0 {
		return "", ErrInvalidJSON
	}
	s = s[start:]

	if json.Valid([]byte(s)) {
		return s, nil
	}

	repaired := balanceAndCleanJSON(s)
	if json.Valid(repaired) {
		return string(repaired), nil
	}
	return "", ErrInvalidJSON
}

// UnmarshalRepaired repairs LLM output and unmarshals it directly into T.
func UnmarshalRepaired[T any](raw string) (T, error) {
	var out T
	cleaned, err := RepairJSON(raw)
	if err != nil {
		return out, err
	}
	if err := json.Unmarshal([]byte(cleaned), &out); err != nil {
		return out, err
	}
	return out, nil
}

func balanceAndCleanJSON(s string) []byte {
	buf := jsonBufPool.Get().(*bytes.Buffer)
	buf.Reset()
	buf.Grow(len(s) + 16)
	defer jsonBufPool.Put(buf)

	stack := make([]byte, 0, 16)
	inString := false
	escaped := false

	for i := 0; i < len(s); i++ {
		c := s[i]
		if inString {
			if escaped {
				buf.WriteByte(c)
				escaped = false
				continue
			}
			switch c {
			case '\\':
				buf.WriteByte(c)
				escaped = true
			case '"':
				buf.WriteByte(c)
				inString = false
			case '\n':
				buf.WriteString(`\n`)
			case '\r':
				buf.WriteString(`\r`)
			case '\t':
				buf.WriteString(`\t`)
			default:
				buf.WriteByte(c)
			}
			continue
		}

		switch c {
		case '/':
			if i+1 < len(s) {
				if s[i+1] == '/' {
					i += 2
					for i < len(s) && s[i] != '\n' && s[i] != '\r' {
						i++
					}
					continue
				} else if s[i+1] == '*' {
					i += 2
					for i+1 < len(s) && !(s[i] == '*' && s[i+1] == '/') {
						i++
					}
					if i+1 < len(s) {
						i++ // skip '/'
					}
					continue
				}
			}
			buf.WriteByte(c)
		case '"':
			inString = true
			buf.WriteByte(c)
		case '{':
			stack = append(stack, '}')
			buf.WriteByte(c)
		case '[':
			stack = append(stack, ']')
			buf.WriteByte(c)
		case '}', ']':
			// Remove trailing comma immediately before closing delimiter.
			trimTrailingComma(buf)
			if len(stack) > 0 && stack[len(stack)-1] == c {
				stack = stack[:len(stack)-1]
				buf.WriteByte(c)
				if len(stack) == 0 {
					res := make([]byte, buf.Len())
					copy(res, buf.Bytes())
					return res
				}
			} else {
				buf.WriteByte(c)
			}
		default:
			buf.WriteByte(c)
		}
	}

	if inString {
		if escaped {
			buf.WriteByte('\\')
		}
		buf.WriteByte('"')
	}
	trimTrailingComma(buf)
	for i := len(stack) - 1; i >= 0; i-- {
		buf.WriteByte(stack[i])
	}
	res := make([]byte, buf.Len())
	copy(res, buf.Bytes())
	return res
}

func trimTrailingComma(buf *bytes.Buffer) {
	b := buf.Bytes()
	i := len(b) - 1
	for i >= 0 && (b[i] == ' ' || b[i] == '\t' || b[i] == '\n' || b[i] == '\r') {
		i--
	}
	if i >= 0 && b[i] == ',' {
		buf.Truncate(i)
	}
}
