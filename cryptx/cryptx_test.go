package cryptx_test

import (
	"crypto/rand"
	"io"
	"testing"

	"github.com/amarnathdbg101-coder/gox/cryptx"
)

func TestEncryptDecrypt(t *testing.T) {
	key := make([]byte, 32)
	_, _ = io.ReadFull(rand.Reader, key)

	original := "Secret Aadhaar/SSN Data 1234-5678-9012"
	encrypted, err := cryptx.Encrypt(key, original)
	if err != nil {
		t.Fatalf("Encrypt failed: %v", err)
	}

	if encrypted == original {
		t.Fatalf("expected ciphertext to differ from original")
	}

	decrypted, err := cryptx.Decrypt(key, encrypted)
	if err != nil {
		t.Fatalf("Decrypt failed: %v", err)
	}

	if decrypted != original {
		t.Fatalf("expected %s, got %s", original, decrypted)
	}

	// Bad key error check
	_, err = cryptx.Encrypt(key[:16], original)
	if err == nil {
		t.Fatalf("expected error for short key")
	}

	// Corrupted ciphertext check
	_, err = cryptx.Decrypt(key, encrypted+"corrupt")
	if err == nil {
		t.Fatalf("expected decryption error for corrupted ciphertext")
	}
}

func TestHMACAndMasking(t *testing.T) {
	secret := []byte("webhook-secret-key-32-bytes-long")
	data := []byte("event_data_payload")

	sig := cryptx.HMAC256(secret, data)
	if !cryptx.VerifyHMAC256(secret, data, sig) {
		t.Fatalf("VerifyHMAC256 failed to match signature")
	}

	if cryptx.VerifyHMAC256(secret, []byte("wrong_payload"), sig) {
		t.Fatalf("VerifyHMAC256 should fail for wrong payload")
	}

	phone := cryptx.MaskPhone("+919876543210")
	if phone != "+9198******10" {
		t.Fatalf("MaskPhone failed: %s", phone)
	}

	email := cryptx.MaskEmail("amarnath@gmail.com")
	if email != "a******h@gmail.com" {
		t.Fatalf("MaskEmail failed: %s", email)
	}

	shortEmail := cryptx.MaskEmail("a@b.com")
	if shortEmail != "a*@b.com" {
		t.Fatalf("MaskEmail short failed: %s", shortEmail)
	}
}

func BenchmarkEncrypt(b *testing.B) {
	key := make([]byte, 32)
	_, _ = io.ReadFull(rand.Reader, key)
	payload := "User Secret Token 123456789"
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_, _ = cryptx.Encrypt(key, payload)
	}
}
