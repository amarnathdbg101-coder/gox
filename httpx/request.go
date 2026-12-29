package httpx

import (
	"net/http"
	"strconv"
	"strings"

	"github.com/amarnathdbg101-coder/gox/validx"
)

// BindAndValidateJSON request body ko JSON se decode karta hai aur automatic struct validation (`validx.Struct`) perform karta hai.
func BindAndValidateJSON[T any](r *http.Request, maxBytes int64) (T, error) {
	dst, err := BindJSON[T](r, maxBytes)
	if err != nil {
		return dst, err
	}

	if err := validx.Struct(&dst); err != nil {
		return dst, err
	}

	return dst, nil
}

// QueryString URL query parameter ko string value me return karta hai, fallback defaultValue ke saath.
func QueryString(r *http.Request, key string, defaultValue string) string {
	if r == nil || r.URL == nil {
		return defaultValue
	}
	val := strings.TrimSpace(r.URL.Query().Get(key))
	if val == "" {
		return defaultValue
	}
	return val
}

// QueryInt URL query parameter ko integer value me parse karta hai, fallback defaultValue ke saath.
func QueryInt(r *http.Request, key string, defaultValue int) int {
	valStr := QueryString(r, key, "")
	if valStr == "" {
		return defaultValue
	}
	n, err := strconv.Atoi(valStr)
	if err != nil {
		return defaultValue
	}
	return n
}

// QueryBool URL query parameter ko boolean value me parse karta hai ("true", "1", "yes").
func QueryBool(r *http.Request, key string, defaultValue bool) bool {
	valStr := strings.ToLower(QueryString(r, key, ""))
	if valStr == "" {
		return defaultValue
	}
	return valStr == "true" || valStr == "1" || valStr == "yes"
}

// PathVar Go 1.22+ http.Request.PathValue(key) ko safely extract karta hai.
func PathVar(r *http.Request, key string) string {
	if r == nil {
		return ""
	}
	return strings.TrimSpace(r.PathValue(key))
}
