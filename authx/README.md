# authx

Zero-dependency, security-hardened authentication, JWT, password hashing, OTP, API key, PKCE, and token revocation library for Go (`github.com/amarnathdbg101-coder/gox/authx`).

## The Problem

Every Go backend ends up rewriting the same authentication building blocks across files:
- JWT signing and verification (often missing strict `alg` pinning, `kid` key rotation, or revocation checks).
- Password hashing and safe re-hashing when security parameters increase.
- Numeric OTP generation (often accidentally introducing modulo bias with `rand % 10`).
- API key hashing, constant-time token comparison, and OAuth2 PKCE helpers.
- In-memory token blacklists that either suffer from a global mutex bottleneck or leak memory forever.

Small mistakes in any of these lead directly to security vulnerabilities (`alg=none` bypass, key-confusion attacks, timing side-channels, or OOM).

## How `authx` Solves It

- **Zero External Dependencies:** Built purely on Go's standard library (`crypto/hmac`, `crypto/ed25519`, `crypto/pbkdf2`, `crypto/rand`, `crypto/subtle`).
- **Hardened JWT Engine:** Supports `HS256`, `HS384`, `HS512`, and `EdDSA` (`Ed25519`) with precomputed headers, strict algorithm pinning (rejects `alg=none` and algorithm mismatches), `O(1)` `kid` key rotation, clock-skew leeway, and `iss`/`aud`/`exp`/`nbf`/`jti` checks.
- **64-Shard `O(1)` Revocation Store:** Uses inline `FNV-1a` sharding across 64 buckets (`RevocationStore`) for minimal lock contention, automatic TTL expiry, and bounded per-shard capacity.
- **PHC-Formatted Password Hashing:** Uses `PBKDF2-HMAC-SHA256` (`DefaultPasswordIterations = 310000`) with random 16-byte salts, constant-time comparison, and `NeedsRehash` for transparent upgrades.
- **Unbiased Crypto Helpers:** Rejection-sampled `GenerateOTP` (zero modulo bias), `GenerateToken`, `GenerateAPIKey` + `HashToken`, `ConstantTimeEqual`, and RFC 7636 `GeneratePKCE` / `VerifyPKCE`.

## Quick Start

### 1. JWT Sign, Verify & Key Rotation

```go
store := authx.NewRevocationStore(authx.WithRevocationSweepInterval(5 * time.Minute))
defer store.Close()

mgr, err := authx.NewHMACManager(
    authx.AlgHS256,
    []byte(os.Getenv("JWT_SECRET")),
    authx.WithKeyID("v2"),
    authx.WithVerifyHMACKey("v1", authx.AlgHS256, []byte(os.Getenv("JWT_OLD_SECRET"))),
    authx.WithIssuer("api.myapp.com"),
    authx.WithAudience("web"),
    authx.WithLeeway(5*time.Second),
    authx.WithRevocationStore(store),
)
if err != nil {
    log.Fatal(err)
}

token, err := mgr.Sign(authx.Claims{
    Subject:   "user-123",
    Audience:  []string{"web"},
    ExpiresAt: time.Now().Add(15 * time.Minute).Unix(),
    ID:        "jti-unique-id",
    Extra:     map[string]any{"role": "admin"},
})

claims, err := mgr.Verify(token)
if errors.Is(err, authx.ErrTokenExpired) {
    // Handle expired token cleanly
}

// Revoke on logout
store.Revoke(claims.ID, time.Unix(claims.ExpiresAt, 0))
```

### 2. Password Hashing & Transparent Rehash

```go
hash, err := authx.HashPassword("my-strong-password")
if err != nil {
    log.Fatal(err)
}

if err := authx.VerifyPassword("my-strong-password", hash); err != nil {
    // Handle authx.ErrPasswordMismatch
}

if authx.NeedsRehash(hash, authx.DefaultPasswordIterations) {
    // Re-hash and update DB on successful login
}
```

### 3. OTP, API Keys & OAuth2 PKCE

```go
otp, _ := authx.GenerateOTP(6) // e.g. "482910" (zero modulo bias)

rawKey, keyHash, _ := authx.GenerateAPIKey("sk_live_", 24)
// Return rawKey once to the user; store keyHash in PostgreSQL.

verifier, challenge, _ := authx.GeneratePKCE()
ok := authx.VerifyPKCE(verifier, challenge)
```

## Typed Errors

`authx` exposes explicit sentinel errors so callers can handle exact failure causes with `errors.Is`:
- `ErrMalformedToken`, `ErrUnsupportedAlgorithm`, `ErrUnknownKeyID`, `ErrInvalidSignature`
- `ErrTokenExpired`, `ErrTokenNotYetValid`, `ErrInvalidIssuer`, `ErrInvalidAudience`, `ErrTokenRevoked`
- `ErrEmptySecret`, `ErrInvalidPasswordHash`, `ErrPasswordMismatch`, `ErrInvalidLength`
