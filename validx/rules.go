package validx

import (
	"encoding/json"
	"fmt"
	"net/netip"
	"net/url"
	"strings"
	"unicode"
	"unicode/utf8"
)

// ValidationErrors saare failed fields ke errors ek clean map me hold karta hai.
// Yeh `error` aur `json.Marshaler` dono implement karta hai taaki seedha API response me bhej sakein.
type ValidationErrors struct {
	Fields map[string]string `json:"errors"`
}

func (e *ValidationErrors) Error() string {
	if e == nil || len(e.Fields) == 0 {
		return ""
	}
	var sb strings.Builder
	sb.WriteString("validation failed: ")
	first := true
	for k, v := range e.Fields {
		if !first {
			sb.WriteString("; ")
		}
		sb.WriteString(k)
		sb.WriteString(": ")
		sb.WriteString(v)
		first = false
	}
	return sb.String()
}

// MarshalJSON `{"errors": {"field": "message"}}` format me serialize karta hai.
func (e *ValidationErrors) MarshalJSON() ([]byte, error) {
	type alias ValidationErrors
	return json.Marshal((*alias)(e))
}

// Rule ek single validation check ko represent karta hai (empty string = valid, non-empty = error message).
type Rule func() string

// Validator zero-reflection fluent validator hai.
type Validator struct {
	errs map[string]string
}

// New ek naya Validator instance banata hai.
func New() *Validator {
	return &Validator{}
}

// Check ek field par ek ya zyada rules run karta hai; pehla failed rule message record hota hai.
func (v *Validator) Check(field string, rules ...Rule) *Validator {
	if _, exists := v.errs[field]; exists {
		return v
	}
	for _, r := range rules {
		if r == nil {
			continue
		}
		if msg := r(); msg != "" {
			if v.errs == nil {
				v.errs = make(map[string]string)
			}
			v.errs[field] = msg
			break
		}
	}
	return v
}

// AddError manually kisi field par custom error add karta hai.
func (v *Validator) AddError(field, msg string) *Validator {
	if msg == "" {
		return v
	}
	if v.errs == nil {
		v.errs = make(map[string]string)
	}
	if _, exists := v.errs[field]; !exists {
		v.errs[field] = msg
	}
	return v
}

// Err agar koi error hai toh *ValidationErrors return karta hai, warna nil.
func (v *Validator) Err() error {
	if len(v.errs) == 0 {
		return nil
	}
	return &ValidationErrors{Fields: v.errs}
}

// --- Boolean Validation Helpers ---

// IsEmail reports whether s is a valid email address.
func IsEmail(s string) bool {
	return isValidEmail(s)
}

// IsURL reports whether s is a valid http or https URL.
func IsURL(s string) bool {
	if s == "" {
		return false
	}
	u, err := url.ParseRequestURI(s)
	return err == nil && (u.Scheme == "http" || u.Scheme == "https") && u.Host != ""
}

// IsUUID reports whether s is a valid 36-character UUID string.
func IsUUID(s string) bool {
	return isValidUUID(s)
}

// IsIP reports whether s is a valid IPv4 or IPv6 address.
func IsIP(s string) bool {
	if s == "" {
		return false
	}
	_, err := netip.ParseAddr(s)
	return err == nil
}

// IsJSON reports whether s is a valid JSON byte sequence.
func IsJSON(s string) bool {
	if s == "" {
		return false
	}
	return json.Valid([]byte(s))
}

// IsAlpha reports whether s contains only letters (A-Z, a-z).
func IsAlpha(s string) bool {
	if s == "" {
		return false
	}
	for _, r := range s {
		if !unicode.IsLetter(r) {
			return false
		}
	}
	return true
}

// IsAlphanumeric reports whether s contains only letters and digits.
func IsAlphanumeric(s string) bool {
	if s == "" {
		return false
	}
	for _, r := range s {
		if !unicode.IsLetter(r) && !unicode.IsDigit(r) {
			return false
		}
	}
	return true
}

// --- Zero-Regex Fast Rules ---

// Required check karta hai ki string whitespace ke alawa empty na ho.
func Required(s string) Rule {
	return func() string {
		if strings.TrimSpace(s) == "" {
			return "is required"
		}
		return ""
	}
}

// MinLen UTF-8 rune length kam se kam min hone ki check lagata hai.
func MinLen(s string, min int) Rule {
	return func() string {
		if utf8.RuneCountInString(s) < min {
			return fmt.Sprintf("must be at least %d characters", min)
		}
		return ""
	}
}

// MaxLen UTF-8 rune length max se zyada na hone ki check lagata hai.
func MaxLen(s string, max int) Rule {
	return func() string {
		if utf8.RuneCountInString(s) > max {
			return fmt.Sprintf("must be at most %d characters", max)
		}
		return ""
	}
}

// Number ordered numeric types ka constraint hai.
type Number interface {
	~int | ~int32 | ~int64 | ~uint | ~uint16 | ~uint32 | ~uint64 | ~float32 | ~float64
}

// Range numeric value ko [min, max] ke beech validate karta hai.
func Range[T Number](val, min, max T) Rule {
	return func() string {
		if val < min || val > max {
			return fmt.Sprintf("must be between %v and %v", min, max)
		}
		return ""
	}
}

// OneOf check karta hai ki val allowed list me se ek ho.
func OneOf[T comparable](val T, allowed ...T) Rule {
	return func() string {
		for _, a := range allowed {
			if val == a {
				return ""
			}
		}
		return "has an invalid value"
	}
}

// Email fast O(L) zero-regex email format validator hai.
func Email(s string) Rule {
	return func() string {
		if s == "" {
			return "" // Optional field ke liye Required() alag lagayein
		}
		if !isValidEmail(s) {
			return "must be a valid email address"
		}
		return ""
	}
}

// URL check karta hai ki string valid http/https URL ho.
func URL(s string) Rule {
	return func() string {
		if s == "" {
			return ""
		}
		if !IsURL(s) {
			return "must be a valid http/https URL"
		}
		return ""
	}
}

// UUID fast O(1) zero-regex UUID (8-4-4-4-12) format validator hai.
func UUID(s string) Rule {
	return func() string {
		if s == "" {
			return ""
		}
		if !isValidUUID(s) {
			return "must be a valid UUID"
		}
		return ""
	}
}

// IP validates that s is a valid IPv4 or IPv6 address.
func IP(s string) Rule {
	return func() string {
		if s == "" {
			return ""
		}
		if !IsIP(s) {
			return "must be a valid IP address"
		}
		return ""
	}
}

// JSON validates that s is a valid JSON payload.
func JSON(s string) Rule {
	return func() string {
		if s == "" {
			return ""
		}
		if !IsJSON(s) {
			return "must be valid JSON"
		}
		return ""
	}
}

// Alpha validates that s contains only letters.
func Alpha(s string) Rule {
	return func() string {
		if s == "" {
			return ""
		}
		if !IsAlpha(s) {
			return "must contain only letters"
		}
		return ""
	}
}

// Alphanumeric validates that s contains only letters and numbers.
func Alphanumeric(s string) Rule {
	return func() string {
		if s == "" {
			return ""
		}
		if !IsAlphanumeric(s) {
			return "must contain only letters and numbers"
		}
		return ""
	}
}

// Custom kisi bhi boolean condition ko validation rule banata hai.
func Custom(ok bool, msg string) Rule {
	return func() string {
		if !ok {
			return msg
		}
		return ""
	}
}

func isValidEmail(s string) bool {
	if len(s) < 3 || len(s) > 254 {
		return false
	}
	for i := 0; i < len(s); i++ {
		if s[i] <= 0x20 || s[i] == 0x7f {
			return false
		}
	}
	local, domain, ok := strings.Cut(s, "@")
	if !ok || local == "" || len(local) > 64 || domain == "" || strings.Contains(domain, "@") {
		return false
	}
	if strings.Contains(domain, "..") {
		return false
	}
	dotIdx := strings.IndexByte(domain, '.')
	return dotIdx > 0 && dotIdx < len(domain)-1 && !strings.HasSuffix(domain, ".")
}

func isValidUUID(s string) bool {
	if len(s) != 36 {
		return false
	}
	for i := 0; i < 36; i++ {
		c := s[i]
		if i == 8 || i == 13 || i == 18 || i == 23 {
			if c != '-' {
				return false
			}
			continue
		}
		isHex := (c >= '0' && c <= '9') || (c >= 'a' && c <= 'f') || (c >= 'A' && c <= 'F')
		if !isHex {
			return false
		}
	}
	return true
}
