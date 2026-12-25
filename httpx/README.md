# `httpx` — Resilient HTTP Client, Hardened Server & JSON Rest

A zero-dependency Go package providing a production-tuned HTTP client with automatic retries, JSON REST shorthands, a Slowloris-hardened HTTP server, and secure JSON request decoding (`github.com/amarnathdbg101-coder/gox/httpx`).

---

## 🚀 Complete Feature & Method Reference

### 1. Hardened Client & REST Shorthands (`Client`)

```go
// Create a client with custom timeout and retries
client := httpx.NewClient(
	httpx.WithTimeout(5 * time.Second),
	httpx.WithResponseHeaderTimeout(3 * time.Second),
	httpx.WithRetries(3),
	httpx.WithMaxBodyBytes(10 * 1024 * 1024), // 10MB limit
	httpx.WithNetwork("tcp"),
)

// 1-line GetJSON shorthand
user, err := httpx.Get[User]("https://api.example.com/users/1")

// Pointer-based GetInto
var u User
err = httpx.GetInto("https://api.example.com/users/1", &u)

// PostJSON shorthand
res, err := httpx.Post[ReqBody, ResBody]("https://api.example.com/users", reqBody)

// Put, Patch, Delete
putRes, err := httpx.PutJSON[Req, Res](ctx, client, url, req)
patchRes, err := httpx.PatchJSON[Req, Res](ctx, client, url, req)
delRes, err := httpx.DeleteJSON[Res](ctx, client, url)
```

### 2. Hardened Server & Graceful Shutdown (`Server`)

```go
// Creates a Slowloris-hardened http.Server with default safe timeouts
srv := httpx.NewServer(":8080", mux,
	httpx.WithReadHeaderTimeout(5 * time.Second),
	httpx.WithReadTimeout(15 * time.Second),
	httpx.WithWriteTimeout(30 * time.Second),
	httpx.WithIdleTimeout(60 * time.Second),
)

// Start server with automatic SIGINT/SIGTERM graceful drain
err := httpx.ListenAndServeGraceful(ctx, srv, 10 * time.Second)
```

### 3. Secure JSON Request Decoding & Responses

```go
// Safely decodes request JSON enforcing max size (MaxBytesReader) and rejecting unknown fields
reqBody, err := httpx.DecodeJSON[MyRequest](w, r, 1 << 20) // 1MB max

// Decodes without needing http.ResponseWriter (CLI / Background tasks)
body, err := httpx.BindJSON[MyRequest](r, 1 << 20)

// Serializes data with Content-Type application/json
httpx.WriteJSON(w, http.StatusOK, data)

// Sends standardized JSON error {"error": "message"}
httpx.WriteError(w, http.StatusBadRequest, "invalid payload")
```

---

## 📋 API Function & Option Cheat Sheet

| Function / Option | Description |
| :--- | :--- |
| `httpx.NewClient(opts...)` | Creates hardened HTTP client with connection pooling |
| `WithTimeout(d)` / `WithRetries(n)` | Client options for timeout and transient retries |
| `Get[T](url)` / `GetJSON[T](ctx, c, url)` | Fetches and decodes JSON GET |
| `Post[Req, Res](url, payload)` | Sends JSON POST request |
| `PutJSON` / `PatchJSON` / `DeleteJSON` | REST PUT, PATCH, DELETE JSON helpers |
| `GetInto(url, &out)` / `PostInto(url, payload, &out)` | Pointer-based JSON fetchers |
| `DecodeJSON[T](w, r, maxBytes)` | Secure JSON decoder (MaxBytes + DisallowUnknownFields) |
| `BindJSON[T](r, maxBytes)` | Secure JSON decoder without `http.ResponseWriter` |
| `WriteJSON(w, status, data)` | Serializes JSON response safely |
| `WriteError(w, status, msg)` | Sends standard JSON error response |
| `NewServer(addr, handler, opts...)` | Slowloris-hardened `http.Server` |
| `ListenAndServeGraceful(ctx, srv, timeout)` | Starts server with graceful shutdown on SIGINT/SIGTERM |
