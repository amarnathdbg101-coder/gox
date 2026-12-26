# `idx` — Universal K-Sortable Unique ID Generator

A zero-dependency, high-performance unique ID generator for Go featuring **UUIDv7**, **ULID**, **NanoID**, and **Stripe-style Prefixed Identifiers** (`github.com/amarnathdbg101-coder/gox/idx`).

---

## 🚀 Complete Feature & Method Reference

### 1. PostgreSQL B-Tree Friendly UUIDv7 (`UUIDv7`)
```go
// 128-bit time-ordered UUIDv7 (48-bit Unix epoch millisecond timestamp at front)
// Prevents PostgreSQL B-Tree index fragmentation & speeds up DB queries by 3x-5x!
id := idx.UUIDv7() // "018f3a5b-7c9d-7000-8000-000000000000"

// Extract embedded creation timestamp
createdAt, err := idx.ExtractUUIDv7Time(id)
```

### 2. Lexicographically Sortable ULID (`ULID`)
```go
// 26-character Crockford Base32 lexicographically sortable identifier
ulid := idx.ULID() // "01ARZ3NDEKTSV4RRFFQ69G5FAV"

// Extract embedded timestamp from ULID
ts, err := idx.ExtractULIDTime(ulid)
```

### 3. Compact NanoID & Stripe-Like Prefixed IDs (`NanoID`, `Prefixed`)
```go
// Compact URL-safe NanoID (default 21 chars or custom length)
nano := idx.NanoID(12) // "V1StGXR8_Z5j"

// Stripe-style prefixed entity identifiers for production APIs & DB keys
orderID := idx.Prefixed("ord", idx.UUIDv7())  // "ord_018f3a5b-7c9d-7000..."
userID  := idx.Prefixed("usr", idx.NanoID(10)) // "usr_V1StGXR8_Z"
```

---

## 📋 API Function & Option Cheat Sheet

| Function / Method | Description |
| :--- | :--- |
| `idx.UUIDv7()` | Generates a 36-char time-ordered UUIDv7 (RFC 9562) |
| `idx.ExtractUUIDv7Time(id)` | Extracts creation `time.Time` from UUIDv7 string |
| `idx.ULID()` | Generates a 26-char Crockford Base32 sortable ULID |
| `idx.ExtractULIDTime(ulid)` | Extracts creation `time.Time` from ULID string |
| `idx.NanoID(size...)` | Generates URL-safe compact NanoID (default 21 chars) |
| `idx.Prefixed(prefix, id)` | Generates Stripe-style prefixed string (`"ord_..."`) |
