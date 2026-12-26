package cryptx

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"errors"
	"fmt"
	"io"
)

var (
	ErrInvalidKeySize  = errors.New("cryptx: key must be 32 bytes for AES-256")
	ErrCiphertextShort = errors.New("cryptx: ciphertext too short")
	ErrDecryptionFailed = errors.New("cryptx: decryption failed (tag mismatch or corrupted data)")
)

// Encrypt encrypts plaintext string using AES-256-GCM with a random 12-byte nonce
// and returns base64 RawURLEncoded string (prepending nonce to ciphertext).
func Encrypt(key []byte, plaintext string) (string, error) {
	if len(key) != 32 {
		return "", ErrInvalidKeySize
	}

	block, err := aes.NewCipher(key)
	if err != nil {
		return "", fmt.Errorf("cryptx: new cipher: %w", err)
	}

	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return "", fmt.Errorf("cryptx: new gcm: %w", err)
	}

	nonce := make([]byte, gcm.NonceSize())
	if _, err := io.ReadFull(rand.Reader, nonce); err != nil {
		return "", fmt.Errorf("cryptx: nonce generation failed: %w", err)
	}

	sealed := gcm.Seal(nonce, nonce, []byte(plaintext), nil)
	return base64.RawURLEncoding.EncodeToString(sealed), nil
}

// Decrypt decrypts base64 RawURLEncoded ciphertext using AES-256-GCM and verifies authentication tag.
func Decrypt(key []byte, ciphertext string) (string, error) {
	if len(key) != 32 {
		return "", ErrInvalidKeySize
	}

	raw, err := base64.RawURLEncoding.DecodeString(ciphertext)
	if err != nil {
		return "", fmt.Errorf("cryptx: invalid base64: %w", err)
	}

	block, err := aes.NewCipher(key)
	if err != nil {
		return "", fmt.Errorf("cryptx: new cipher: %w", err)
	}

	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return "", fmt.Errorf("cryptx: new gcm: %w", err)
	}

	nonceSize := gcm.NonceSize()
	if len(raw) < nonceSize {
		return "", ErrCiphertextShort
	}

	nonce, payload := raw[:nonceSize], raw[nonceSize:]
	plain, err := gcm.Open(nil, nonce, payload, nil)
	if err != nil {
		return "", ErrDecryptionFailed
	}

	return string(plain), nil
}

// HMAC256 computes HMAC-SHA256 signature over data using secret key.
func HMAC256(secret []byte, data []byte) string {
	mac := hmac.New(sha256.New, secret)
	mac.Write(data)
	return base64.RawURLEncoding.EncodeToString(mac.Sum(nil))
}

// VerifyHMAC256 compares HMAC-SHA256 signature in constant-time against expected signature.
func VerifyHMAC256(secret []byte, data []byte, expectedSig string) bool {
	sig := HMAC256(secret, data)
	return subtle.ConstantTimeCompare([]byte(sig), []byte(expectedSig)) == 1
}
