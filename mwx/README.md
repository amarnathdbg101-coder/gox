# `mwx` — Production HTTP Middleware Suite

A zero-dependency HTTP middleware suite for Go providing security, observability, rate-limiting, CORS, compression, and request tracing (`github.com/amarnathdbg101-coder/gox/mwx`).

---

## 🚀 Complete Feature & Method Reference

```go
handler := mwx.Chain(
	mux,
	mwx.RequestID(),
	mwx.Logger(logger),
	mwx.SecurityHeaders(),
	mwx.NoCache(),
	mwx.CORS(mwx.WithAllowedOrigins("*")),
	mwx.Recover(mwx.WithRecoverLogger(logger)),
	mwx.Timeout(30 * time.Second),
	mwx.MaxBodyBytes(1 << 20),
)
```

---

## 📋 Complete Middleware Function Reference

| Middleware / Function | Description | Options / Customization |
| :--- | :--- | :--- |
| `mwx.Chain(handler, mws...)` | Chains middlewares left-to-right | — |
| `mwx.RequestID(opts...)` | Assigns unique correlation ID per request | `WithRequestIDHeader`, `WithRequestIDGenerator` |
| `mwx.Logger(opts...)` | Structured `slog` access logger | `WithLogger`, `WithSkipPaths`, `WithSkipFunc` |
| `mwx.Recover(opts...)` | Panic recovery returning 500 JSON error | `WithRecoverLogger`, `WithStackTrace`, `WithPanicHandler` |
| `mwx.SecurityHeaders()` | OWASP security headers (X-Content-Type, X-Frame) | — |
| `mwx.CORS(opts...)` | Full CORS preflight (OPTIONS) handling | `WithAllowedOrigins`, `WithAllowedMethods`, `WithAllowCredentials` |
| `mwx.Timeout(d)` | Context deadline request timeout | — |
| `mwx.MaxBodyBytes(limit)` | Request body size limiter (OOM/DoS protection) | — |
| `mwx.NoCache()` | Disables browser & proxy caching | — |
| `mwx.StripSlashes()` | Removes trailing slashes from URL paths | — |
| `mwx.SetHeader(key, val)` | Injects custom response header | — |
| `mwx.Heartbeat(endpoint)` | Ultra-fast health check bypassing heavy middlewares | Default: `"/health"` |
| `mwx.RealIP(opts...)` | Extracts client IP from X-Forwarded-For safely | Trusted proxy filtering |
| `mwx.RateLimit(rps, burst)` | Token-bucket IP rate limiting | — |
| `mwx.Compress(level)` | Gzip compression negotiation | Exclude filtering |
