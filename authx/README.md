# 🛡️ `authx` — Secure Authentication, Passwords & JWT

A zero-dependency Go package for **OWASP-compliant password hashing** and **strict JWT signing & verification** (`github.com/amarnathdbg101-coder/gox/authx`).

---

## 💻 Quick Start Guide

### 1. Secure Password Hashing (PBKDF2-HMAC-SHA256)
```go
// Hash password (310,000 iterations + random salt)
hash, err := authx.HashPassword("UserSecurePass123!")
if err != nil {
	log.Fatal(err)
}

// Verify password (Constant-time comparison)
err = authx.VerifyPassword("UserSecurePass123!", hash)
if err != nil {
	fmt.Println("Invalid password!")
}
```

### 2. JWT Generation & Verification (1-Line Shorthands)
```go
// Sign JWT token
token, err := authx.SignToken([]byte("my-super-secret-key-32-bytes"), authx.Claims{
	Subject:   "user_42",
	ExpiresAt: time.Now().Add(24 * time.Hour).Unix(),
	Extra: map[string]any{
		"role": "admin",
	},
})

// Verify JWT token
claims, err := authx.VerifyToken([]byte("my-super-secret-key-32-bytes"), token)
if err == nil {
	fmt.Println("Authenticated user ID:", claims.Subject)
}
```

---

## 📋 API Cheat Sheet

| Function / Method | Description | Example |
| :--- | :--- | :--- |
| `authx.HashPassword(pwd, opts...)` | PBKDF2 PHC hashed password | `hash, _ := authx.HashPassword("pass")` |
| `authx.VerifyPassword(pwd, hash)` | Timing-safe verification | `err := authx.VerifyPassword("pass", hash)` |
| `authx.SignToken(secret, claims)` | 1-line HS256 JWT generation | `token, _ := authx.SignToken(secret, claims)` |
| `authx.VerifyToken(secret, token)` | 1-line JWT parsing & validation | `claims, _ := authx.VerifyToken(secret, tok)` |
| `JWTManager.VerifyBearer(header)` | Extracts & verifies Bearer token | `claims, _ := mgr.VerifyBearer(r.Header.Get("Authorization"))` |
