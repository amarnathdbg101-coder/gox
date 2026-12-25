# 📖 `gox` Official Engineering Manual & Documentation

A comprehensive, 100% detailed package-by-package manual for the zero-dependency Go toolkit (`github.com/amarnathdbg101-coder/gox`).

---

## Table of Contents
1. [`envx` — Environment & Configuration Loader](#1-envx--environment--configuration-loader)
2. [`dbx` — PostgreSQL & Database Helpers](#2-dbx--postgresql--database-helpers)
3. [`authx` — Security, Passwords & JWT Auth](#3-authx--security-passwords--jwt-auth)
4. [`cachex` — 64-Shard LRU + TTL In-Memory Cache](#4-cachex--64-shard-lru--ttl-in-memory-cache)
5. [`httpx` & `mwx` — Resilient HTTP & Middleware Suite](#5-httpx--mwx--resilient-http--middleware-suite)
6. [`jobx` — Background Job Queue](#6-jobx--background-job-queue)
7. [`resilx` — Fault Tolerance & Resilience Toolkit](#7-resilx--fault-tolerance--resilience-toolkit)
8. [`validx` — Type-Safe Input & Struct Validator](#8-validx--type-safe-input--struct-validator)
9. [`eventx` — In-Process Event Bus & HMAC Webhooks](#9-eventx--in-process-event-bus--hmac-webhooks)
10. [`tgx` — High-Performance Telegram Bot API Client](#10-tgx--high-performance-telegram-bot-api-client)

---

## 1. `envx` — Environment & Configuration Loader

### 🎯 Problem Solved
Traditional Go config libraries pull in 20-40+ external dependencies, struggle with typed slices (`[]int`, `[]bool`), and risk accidentally leaking database passwords or JWT secrets into production logs (`slog` or `fmt.Println`). `envx` provides zero-dependency streaming `.env` parsing, leak-proof `envx.Secret`, and struct binding with fail-fast validation.

### 🚀 How to Use in a Project
```go
type Config struct {
	Port    int           `env:"PORT" default:"8080"`
	APIKey  envx.Secret   `env:"API_KEY,required"`
	Hosts   []string      `env:"ALLOWED_HOSTS" envDivider:";"`
}

var cfg Config
if err := envx.Load(&cfg, envx.WithFile(".env")); err != nil {
	log.Fatal(err)
}
```

### 📋 Function Reference, Pros & Cons

#### `envx.Get[T any](key string, fallback T) T`
- **What**: Reads a typed environment variable (supports `string`, `int`, `int64`, `float64`, `bool`, `time.Duration`, `Secret`, and typed slices like `[]int`, `[]bool`, `[]string`) with a fallback.
- **Pros**: Type-safe generics, zero reflection overhead for simple lookups, safe fallback.
- **Cons**: Does not report missing keys as errors (returns fallback instead).

#### `envx.Must[T any](key string) T`
- **What**: Reads a typed environment variable or panics if the key is missing or invalid.
- **Pros**: Fails fast at startup if critical config is absent.
- **Cons**: Triggers a runtime panic if misconfigured.

#### `envx.Load(target any, opts ...LoadOption) error`
- **What**: Binds environment variables to struct fields using `env:""`, `default:""`, `required:""`, and `envPrefix:""` tags, accumulating all validation errors.
- **Pros**: Fail-fast multi-error reporting (shows all missing fields at once).
- **Cons**: Uses reflection during struct initialization (cached per type).

#### `envx.Secret` Type
- **What**: A custom string wrapper that masks its value as `"[REDACTED]"` in `fmt`, `slog`, and JSON/Text marshaling, exposing `.Reveal()` only when needed.
- **Pros**: Eliminates accidental secret leakage in logs or API responses.
- **Cons**: Requires calling `.Reveal()` explicitly when passing the raw value to external clients.

---

## 2. `dbx` — PostgreSQL & Database Helpers

### 🎯 Problem Solved
Go's standard `database/sql` is lazy (`sql.Open` doesn't verify connectivity), lacks safe connection pool defaults (`MaxOpenConns(0)` can crash PostgreSQL), and boilerplate transactions (`Begin`, `Commit`, `Rollback` on panic) are error-prone. `dbx` provides fail-fast pool setup, panic-safe transactions with retries, advisory locks, and raw SQL migrations.

### 🚀 How to Use in a Project
```go
db, err := dbx.Connect(ctx, "pgx", dsn, dbx.WithMaxOpenConns(25))
if err != nil {
	log.Fatal(err)
}
defer db.Close()

err = dbx.WithTx(ctx, db, func(tx *sql.Tx) error {
	_, err := tx.ExecContext(ctx, "UPDATE accounts SET balance = balance - 100 WHERE id = 1")
	return err
}, dbx.WithRetry(3))
```

### 📋 Function Reference, Pros & Cons

#### `dbx.Connect(ctx, driverName, dsn string, opts ...PoolOption) (*sql.DB, error)`
- **What**: Opens a database connection, applies production pool limits, and pings immediately with a timeout.
- **Pros**: Fail-fast startup discovery of dead databases or bad credentials.
- **Cons**: Requires a valid driver (like `pgx/v5/stdlib`) registered beforehand.

#### `dbx.WithTx(ctx, db, fn func(*sql.Tx) error, opts ...TxOption) error`
- **What**: Panic-safe transaction wrapper. Commits on `nil` error, rolls back on error or panic (re-panicking afterwards), with optional transient retry (`WithRetry`).
- **Pros**: Eliminates manual rollback boilerplate, prevents connection pool leaks during panics.
- **Cons**: Callback function must be pure transaction operations.

#### `dbx.WithAdvisoryLock(ctx, db, key string, fn, opts...) error`
- **What**: Acquires a PostgreSQL transaction-scoped advisory lock (`pg_advisory_xact_lock`) using an FNV-1a 64-bit hashed key.
- **Pros**: Zero connection leaks (locks automatically release on commit/rollback), prevents duplicate background cron executions.
- **Cons**: Blocks until the lock is acquired (use `TryAdvisoryLock` for non-blocking).

#### `dbx.Migrate(ctx, db, fsys fs.FS, dir string) error`
- **What**: Runs sorted raw `.sql` migration files from `embed.FS` inside an advisory lock, tracking applied versions in `schema_migrations`.
- **Pros**: Zero-dependency migration runner, race-free across multiple server instances.
- **Cons**: Forward-only migrations (`.down.sql` files are automatically skipped).

---

## 3. `authx` — Security, Passwords & JWT Auth

### 🎯 Problem Solved
Implementing secure password hashing and JWT authentication from scratch often leads to weak hashing algorithms, missing clock-skew leeway, or vulnerability to timing attacks. `authx` provides OWASP-compliant PBKDF2 password hashing, constant-time verification, and ECDSA/Ed25519/HMAC JWT signing and verification.

### 🚀 How to Use in a Project
```go
// Password
hash, _ := authx.HashPassword("my-secret-password")
err := authx.VerifyPassword("my-secret-password", hash)

// JWT
token, _ := authx.SignToken([]byte("jwt-secret"), authx.Claims{Subject: "user-42"})
claims, _ := authx.VerifyToken([]byte("jwt-secret"), token)
```

### 📋 Function Reference, Pros & Cons

#### `authx.HashPassword(password string, opts ...) (string, error)`
- **What**: Hashes plaintext password using PBKDF2-HMAC-SHA256 with 310,000 iterations and random salt (PHC format).
- **Pros**: OWASP compliant, highly secure against brute-force attacks.
- **Cons**: Computationally heavier than bcrypt (by design for security).

#### `authx.VerifyPassword(password, encodedHash string) error`
- **What**: Verifies password against PHC hash using constant-time comparison (`subtle.ConstantTimeCompare`).
- **Pros**: Resistant to timing side-channel attacks.
- **Cons**: Returns an error on mismatch rather than boolean.

#### `authx.SignToken(secret []byte, claims Claims) (string, error)`
- **What**: Signs claims using HS256 algorithm and secret key.
- **Pros**: Fast 1-line JWT generation.
- **Cons**: Uses symmetric HMAC (use `NewECDSAManager` for asymmetric keys).

#### `JWTManager.Verify(token string) (Claims, error)`
- **What**: Parses, cryptographically verifies, and validates JWT (expiration, nbf, issuer, audience, and revocation store).
- **Pros**: Comprehensive claims validation with clock-skew leeway.
- **Cons**: Strict algorithm pinning rejects mismatched signatures.

---

## 4. `cachex` — 64-Shard LRU + TTL In-Memory Cache

### 🎯 Problem Solved
Standard Go caches either lock the entire map (causing high contention on multi-core CPUs) or lack TTL expiration and LRU eviction. `cachex` provides a power-of-2 sharded cache (`64` shards) with FNV-1a bitmask hashing, Singleflight (`GetOrLoad`) for Cache Stampede protection, and zero-allocation intrusive doubly-linked list nodes.

### 🚀 How to Use in a Project
```go
c := cachex.New[string, string](cachex.WithDefaultTTL[string, string](5 * time.Minute))
c.Set("key", "value")
val, found := c.Get("key")
```

### 📋 Function Reference, Pros & Cons

#### `cachex.New[K comparable, V any](opts ...Option[K, V]) *Cache[K, V]`
- **What**: Constructs a sharded LRU+TTL cache with configurable max entries, default TTL, and background sweep intervals.
- **Pros**: Extremely low lock contention, bounded memory usage.
- **Cons**: Stores data purely in-memory (not distributed across Redis).

#### `Cache.GetOrLoad(ctx, key, ttl, loader)`
- **What**: Checks cache; on miss, runs `loader` exactly once using Singleflight to prevent concurrent duplicate queries (Cache Stampede protection).
- **Pros**: Saves downstream databases from thundering herds during cache misses.
- **Cons**: Loader execution must be concurrent-safe.

---

## 5. `httpx` & `mwx` — Resilient HTTP & Middleware Suite

### 🎯 Problem Solved
Go's standard `http.Client` lacks default timeouts, automatic retries, and response body size limits. `httpx` provides a production-tuned HTTP client with exponential backoff + jitter retries, JSON REST shorthands, and a Slowloris-hardened HTTP server. `mwx` provides production middlewares like Request ID tracing, structured logging (`slog`), CORS, and panic recovery.

### 🚀 How to Use in a Project
```go
client := httpx.NewClient(httpx.WithTimeout(5 * time.Second), httpx.WithRetries(3))
res, err := httpx.GetJSON[MyResponse](ctx, client, "https://api.example.com/data")
```

### 📋 Function Reference, Pros & Cons

#### `httpx.NewClient(opts ...ClientOption) *Client`
- **What**: Creates an HTTP client with connection pooling, timeouts, automatic retries, and 10MB response OOM protection.
- **Pros**: Production hardened out-of-the-box, automatic retry on transient 5xx/429 errors.
- **Cons**: Retries are only applied to idempotent methods (GET, HEAD, PUT, DELETE).

#### `httpx.DecodeJSON[T any](w, r, maxBytes) (T, error)`
- **What**: Safely decodes request JSON enforcing max size (`MaxBytesReader`), rejecting unknown fields (`DisallowUnknownFields`) and trailing data.
- **Pros**: Strong protection against JSON body pollution and large payload DoS attacks.
- **Cons**: Strictly rejects unknown JSON fields.

#### `mwx.Chain(handler, middlewares...) http.Handler`
- **What**: Chains multiple HTTP middlewares left-to-right.
- **Pros**: Clean, readable middleware composition.
- **Cons**: Order of middleware execution matters.

---

## 6. `jobx` — Background Job Queue

### 🎯 Problem Solved
Executing background tasks via raw `go func()` can crash the server on unhandled panics or drop events on server shutdown. `jobx` provides an in-process priority + delayed background job engine with exponential backoff retries, idempotency key deduplication, bounded Dead Letter Queue (DLQ), and graceful shutdown.

### 🚀 How to Use in a Project
```go
q := jobx.NewQueue(jobx.WithWorkers(4))
q.Start()
defer q.Shutdown(ctx)

_, err := q.EnqueueFunc(func(ctx context.Context) error {
	// background work
	return nil
})
```

### 📋 Function Reference, Pros & Cons

#### `jobx.NewQueue(opts ...Option) *Queue`
- **What**: Constructs a priority and delayed background queue with worker pool and DLQ.
- **Pros**: Panic recovery, automatic exponential backoff retries, graceful drain on shutdown.
- **Cons**: In-memory queue (job state lost if process crashes without persistence).

---

## 7. `resilx` — Fault Tolerance & Resilience Toolkit

### 🎯 Problem Solved
Calling external APIs without resilience mechanisms causes cascading failures. `resilx` provides sliding-window circuit breakers, 64-shard token bucket rate limiters, full-jitter exponential backoff retries, and concurrent execution bulkheads.

### 🚀 How to Use in a Project
```go
policy := resilx.NewPolicy[string]().
	WithBulkhead(16, 100 * time.Millisecond).
	WithRateLimiter(50, 10).
	WithCircuitBreaker(resilx.NewCircuitBreaker()).
	WithRetries(resilx.WithMaxAttempts(3))

res, err := policy.Execute(ctx, apiCallFn)
```

---

## 8. `validx` — Type-Safe Input & Struct Validator

### 🎯 Problem Solved
Heavy validation libraries rely on slow regex and parse struct tags on every request. `validx` provides zero-regex fast validators (`Email`, `UUID`, `URL`, `IP`, `JSON`, `Alpha`), compiled tag caching (`sync.RWMutex`), and slice of structs validation (`items[0].name`).

### 🚀 How to Use in a Project
```go
type Request struct {
	Email string `json:"email" validate:"required,email"`
}
err := validx.Struct(&req)
```

---

## 9. `eventx` — In-Process Event Bus & HMAC Webhooks

### 🎯 Problem Solved
Decoupling domain events and securing outgoing/incoming webhooks without external message brokers. `eventx` provides exact and wildcard topic subscriptions (`"order.*"`), `Once` handlers, batch publishing, and replay-protected HMAC-SHA256 webhook signatures (`t=<unix>,v1=<hex>`).

---

## 10. `tgx` — High-Performance Telegram Bot API Client

### 🎯 Problem Solved
Communicating with Telegram Bot API with built-in rate pacing (preventing `429 FLOOD_WAIT`), multipart file streaming, and HTML/Markdown formatting.

---

### 🌟 Summary
The `gox` toolkit gives you enterprise-grade building blocks while preserving 100% control over pure Go standard library code. Every package is optimized for speed, low memory allocation, and thread safety.
