# `httpx` — Resilient HTTP Client & Hardened Server Toolkit

A zero-dependency Go package that fixes the dangerous defaults of `net/http` on both the **client** and **server** sides.

---

## The Problem

1. **`http.DefaultClient` Hangs & Bottlenecks:** It has no timeout (`0`) and keeps only 2 idle connections per host, causing goroutine leaks and slow handshakes under load.
2. **Response Memory Bombs (OOM):** Reading an unbounded `resp.Body` lets a huge upstream response crash your server.
3. **Missing Retries:** Transient `429` / `502` / `503` / `504` errors need exponential backoff with jitter and `Retry-After` support — without retrying non-idempotent `POST` requests.
4. **Slowloris Attacks:** `http.ListenAndServe` has `ReadHeaderTimeout: 0`, letting slow clients exhaust server file descriptors.
5. **Unsafe JSON Decoding:** `json.NewDecoder(r.Body).Decode` without `http.MaxBytesReader` allows unbounded request body attacks and silently ignores unknown fields.
6. **Boilerplate & Crashes:** Every API needs panic recovery, `X-Request-ID` (sanitized against log injection), structured `slog` logging, and graceful shutdown.

## The Solution

- **Tuned HTTP Client (`NewClient`):** Configures `http.Transport` pooling (`100` max idle, `10` per host, `3s` dial timeout), `10MB` max response size, and safe idempotent retries with jitter + `Retry-After`.
- **1-Line Typed JSON Calls:** `GetJSON[T]`, `PostJSON[Req, Res]`, and `DoJSON[T]` (for custom headers like `Authorization`).
- **Safe Server JSON (`DecodeJSON[T]` / `WriteJSON` / `WriteError`):** Enforces `MaxBytesReader`, `DisallowUnknownFields`, rejects trailing garbage, and gives exact error messages (byte offset, field name, type).
- **Hardened Server (`NewServer` + `ListenAndServeGraceful`):** Sets `ReadHeaderTimeout: 5s`, `ReadTimeout: 15s`, `WriteTimeout: 30s`, `IdleTimeout: 60s`, and drains active requests on `SIGINT`/`SIGTERM`.
- **Standard Middlewares (`Chain`, `RequestID`, `Recover`, `Logger`):** Works with both `net/http` and `chi`.

---

## Quick Start

### 1. Resilient HTTP Client

```go
client := httpx.NewClient(
	httpx.WithTimeout(5*time.Second),
	httpx.WithRetries(3),
	httpx.WithMaxBodyBytes(2<<20), // 2 MB limit
)

// Simple GET
user, err := httpx.GetJSON[User](ctx, client, "https://api.example.com/users/1")

// Simple POST
created, err := httpx.PostJSON[CreateUser, User](ctx, client, "https://api.example.com/users", payload)

// Custom request with Authorization header
req, _ := http.NewRequestWithContext(ctx, http.MethodPut, "https://api.example.com/me", body)
req.Header.Set("Authorization", "Bearer "+token)
updated, err := httpx.DoJSON[User](client, req)
```

### 2. Hardened Server + JSON + Middlewares

```go
logger := slog.New(slog.NewJSONHandler(os.Stdout, nil))

mux := http.NewServeMux()
mux.HandleFunc("POST /users", func(w http.ResponseWriter, r *http.Request) {
	req, err := httpx.DecodeJSON[CreateUser](w, r, 1<<20) // 1 MB max
	if err != nil {
		httpx.WriteError(w, http.StatusBadRequest, err.Error())
		return
	}
	httpx.WriteJSON(w, http.StatusCreated, req)
})

handler := httpx.Chain(
	mux,
	httpx.RequestID(),      // Generates or sanitizes X-Request-ID
	httpx.Logger(logger),   // Logs method, path, status, duration_ms, request_id
	httpx.Recover(logger),  // Catches panics -> returns 500 JSON safely
)

srv := httpx.NewServer(":8080", handler)
if err := httpx.ListenAndServeGraceful(ctx, srv, 10*time.Second); err != nil {
	logger.Error("server stopped", "err", err)
}
```

---

## API Reference

| Helper | Purpose |
| :--- | :--- |
| `httpx.NewClient(opts...)` | Pooled client with `WithTimeout`, `WithResponseHeaderTimeout`, `WithNetwork` (`tcp`/`tcp4`/`tcp6`), `WithRetries`, `WithMaxBodyBytes`, `WithTransport` |
| `httpx.GetJSON[T]` / `PostJSON[Req, Res]` / `DoJSON[T]` | Size-limited, leak-free typed JSON client calls |
| `httpx.DecodeJSON[T](w, r, maxBytes)` | Strict JSON body decoder with exact syntax/type/size errors |
| `httpx.WriteJSON` / `WriteError` | Clean JSON responses (`204 No Content` safe) |
| `httpx.Chain` / `RequestID` / `Recover` / `Logger` | `net/http` & `chi` compatible middlewares |
| `httpx.NewServer(addr, handler, opts...)` | Slowloris-hardened `*http.Server` |
| `httpx.ListenAndServeGraceful(ctx, srv, timeout)` | Graceful shutdown on `SIGINT`/`SIGTERM` or context cancel |
