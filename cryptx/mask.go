package cryptx

import (
	"strings"
)

// MaskPhone masks phone number for log/UI privacy (e.g. "+919876543210" -> "+9198******10").
func MaskPhone(phone string) string {
	s := strings.TrimSpace(phone)
	if len(s) <= 4 {
		return "****"
	}
	if len(s) <= 8 {
		return s[:2] + "****" + s[len(s)-2:]
	}
	prefix := s[:5]
	suffix := s[len(s)-2:]
	maskLen := len(s) - 7
	if maskLen < 4 {
		maskLen = 4
	}
	return prefix + strings.Repeat("*", maskLen) + suffix
}

// MaskEmail masks email address for log/UI privacy (e.g. "amarnath@gmail.com" -> "a******h@gmail.com").
func MaskEmail(email string) string {
	s := strings.TrimSpace(email)
	parts := strings.Split(s, "@")
	if len(parts) != 2 || parts[0] == "" || parts[1] == "" {
		return "****"
	}
	local, domain := parts[0], parts[1]
	if len(local) <= 2 {
		return local[:1] + "*@" + domain
	}
	first := local[:1]
	last := local[len(local)-1:]
	maskLen := len(local) - 2
	if maskLen < 4 {
		maskLen = 4
	}
	return first + strings.Repeat("*", maskLen) + last + "@" + domain
}
