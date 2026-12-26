# `cryptx` — High-Security Data Encryption & Masking

A zero-dependency cryptography library for Go featuring **AES-256-GCM data-at-rest encryption**, **constant-time HMAC-SHA256 verification**, and **PII masking for logs & UI** (`github.com/amarnathdbg101-coder/gox/cryptx`).

---

## 🚀 Complete Feature & Method Reference

### 1. One-Line AES-256-GCM Encryption & Decryption (`Encrypt`, `Decrypt`)
```go
key := []byte("32-byte-secret-key-for-aes-256!!") // Must be 32 bytes

// Encrypt sensitive plaintext into base64 RawURLEncoded ciphertext with 12-byte random nonce
ciphertext, err := cryptx.Encrypt(key, "1234-5678-9012")

// Decrypt & verify authentication tag (constant-time check)
plaintext, err := cryptx.Decrypt(key, ciphertext)
```

### 2. Constant-Time HMAC-SHA256 (`HMAC256`, `VerifyHMAC256`)
```go
secret := []byte("webhook-signing-key")

// Compute HMAC-SHA256 signature
sig := cryptx.HMAC256(secret, []byte(payload))

// Constant-time verification (timing-attack proof)
isValid := cryptx.VerifyHMAC256(secret, []byte(payload), sig)
```

### 3. PII Log & UI Masking (`MaskPhone`, `MaskEmail`)
```go
maskedPhone := cryptx.MaskPhone("+919876543210")   // "+9198******10"
maskedEmail := cryptx.MaskEmail("amarnath@gmail.com") // "a******h@gmail.com"
```

---

## 📋 API Function & Option Cheat Sheet

| Function / Method | Description |
| :--- | :--- |
| `cryptx.Encrypt(key, plaintext)` | Encrypts string using AES-256-GCM with random 12-byte nonce |
| `cryptx.Decrypt(key, ciphertext)` | Decrypts base64 RawURLEncoded string and verifies GCM tag |
| `cryptx.HMAC256(secret, data)` | Generates HMAC-SHA256 signature string |
| `cryptx.VerifyHMAC256(secret, data, sig)` | Constant-time HMAC signature verification (`subtle.ConstantTimeCompare`) |
| `cryptx.MaskPhone(phone)` | Masks phone number string for logs and UI privacy |
| `cryptx.MaskEmail(email)` | Masks email string for logs and UI privacy |
