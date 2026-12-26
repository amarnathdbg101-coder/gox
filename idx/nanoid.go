package idx

import (
	"crypto/rand"
	"io"
)

const defaultAlphabet = "_-0123456789abcdefghijklmnopqrstuvwxyzABCDEFGHIJKLMNOPQRSTUVWXYZ"

// NanoID generates a compact URL-safe random string identifier (default 21 characters).
func NanoID(size ...int) string {
	n := 21
	if len(size) > 0 && size[0] > 0 {
		n = size[0]
	}

	bytes := make([]byte, n)
	if _, err := io.ReadFull(rand.Reader, bytes); err != nil {
		return ""
	}

	res := make([]byte, n)
	for i := 0; i < n; i++ {
		res[i] = defaultAlphabet[bytes[i]&63]
	}
	return string(res)
}

// Prefixed generates a Stripe-like prefixed identifier (e.g. "ord_018f3a5b...", "usr_V1StGXR8...").
func Prefixed(prefix, id string) string {
	if prefix == "" {
		return id
	}
	return prefix + "_" + id
}
