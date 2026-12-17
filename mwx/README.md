# `mwx` — Complete, Zero-Dependency Go HTTP Middleware Suite

A flexible, lightweight, production-grade middleware library for Go's `net/http` and `chi` routers — **zero external dependencies**.

---

## Why `mwx`? (Market Audit & Problem)

Normally, building a production Go API requires installing **4–5 separate third-party libraries** (`chi/middleware`, `rs/cors`, `unrolled/secure`, `ulule/limiter`, `klauspost/compress`), each with different APIs and classic traps:
- **IP Spoofing:** Trusting `X-Forwarded-For` blindly lets attackers bypass rate limits.
- **CORS Footgun:** Combining `Access-Control-Allow-Origin: *` with `Allow-Credentials: true` breaks browsers and security.
- **Gzip Memory Leaks:** Creating a new `gzip.Writer` per request wastes CPU/RAM, and compressing `204`/`304` or `image/*` breaks HTTP clients.
- **Goroutine Leaks:** Rate limiters with background cleanup goroutines leak in tests or short-lived services.
- **Broken `http.ResponseWriter`:** Naive wrappers break `http.Flusher` (SSE), `http.Hijacker` (WebSockets), and `http.ResponseController`.

## The Solution

`mwx` gives you **13 composable, customizable middlewares** in one clean, zero-dependency package:
- **100% `net/http` & `chi` Compatible:** Standard `func(http.Handler) http.Handler`.
- **Works Out of the Box + Fully Customizable:** Every middleware works with zero args (`mwx.CORS()`) and accepts `With...` functional options.
- **Fast & Leak-Free:** `sync.Pool` for gzip, `netip.Prefix` for zero-alloc CIDR checks, `crypto/subtle` for timing-safe auth, and lazy TTL cleanup in `RateLimit`.

---

## Recommended Production Stack (Outside → Inside)

Order matters! Place outer layers first in `mwx.Chain(...)`:

```go
handler := mwx.Chain(
	mux,
	mwx.Heartbeat("/health"),                         // 1. Fast health check (bypasses heavy layers)
	mwx.Recover(mwx.WithRecoverLogger(logger)),       // 2. Outermost panic shield
	mwx.RequestID(),                                  // 3. Correlation ID (CRLF-safe)
	mwx.RealIP(mwx.WithTrustedProxies("10.0.0.0/8")), // 4. Spoofing-safe client IP
	mwx.Logger(mwx.WithLogger(logger)),               // 5. Structured slog (5xx=Error, 4xx=Warn)
	mwx.SecurityHeaders(mwx.WithCSP("default-src 'self'")), // 6. XSS / Clickjacking headers
	mwx.CORS(mwx.WithAllowedOrigins("https://app.example.com"), mwx.WithAllowCredentials()), // 7. CORS + preflight
	mwx.RateLimit(mwx.WithRate(50, 100)),             // 8. Token-bucket rate limiter
	mwx.Timeout(15*time.Second),                      // 9. Per-request context deadline
	mwx.MaxBodyBytes(1<<20),                          // 10. 1 MB request body limit
	mwx.Compress(),                                   // 11. Pooled gzip compression
)
```

---

## All Included Middlewares

| Category | Middleware | Key Features |
| :--- | :--- | :--- |
| **Composition** | `Chain`, `Use`, `Conditional` | Group middlewares or skip/apply dynamically per request |
| **Stability** | `Recover` | Catches panics, logs stack trace, custom `WithPanicHandler` |
| **Tracing** | `RequestID`, `GetRequestID` | Custom header/generator, CRLF/log-injection safe |
| **Logging** | `Logger` | Structured `slog` with status-based levels, `WithSkipPaths` |
| **Network** | `RealIP`, `GetRealIP` | Trusted proxy CIDR check (`netip.Prefix`) stops IP spoofing |
| **Security** | `CORS` | Preflight `OPTIONS`, dynamic `WithAllowOriginFunc`, blocks `*` + credentials bug |
| **Security** | `SecurityHeaders` | `nosniff`, `DENY`, `Referrer-Policy`, `Permissions-Policy`, `CSP`, `HSTS` |
| **Traffic** | `RateLimit` | Per-IP/custom-key Token Bucket, `X-RateLimit-*` + `Retry-After`, lazy TTL cleanup |
| **Auth** | `BasicAuth`, `BearerAuth`, `ConstantTimeEqual` | Timing-attack safe (`crypto/subtle`), injects auth user into `context` |
| **Performance** | `Compress` | `sync.Pool` gzip, skips `204`/`304`/images/WebSockets, supports `Flush()` |
| **Resilience** | `Timeout`, `MaxBodyBytes`, `Heartbeat` | Context deadline (streaming-safe), DoS body cap, fast `/health` |
