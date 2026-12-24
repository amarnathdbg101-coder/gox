# `validx` — Fast, Zero-Regex Input & Struct Validator

A zero-dependency Go validation package with **two easy modes** (`github.com/amarnathdbg101-coder/gox/validx`):
1. **Fluent Builder (`validx.New()`):** Zero reflection, zero regex, maximum speed.
2. **Struct Tags (`validx.Struct(&req)`):** Python/Pydantic-style tags with **cached tag compilation**, automatic `json` field names, and recursive slice of structs validation (`items[0].email`).

---

## Features & Highlights

- **Zero-Regex Fast Rules:** `Email`, `URL`, `UUID`, `IP`, `JSON`, `Alpha`, `Alphanumeric`, `Required`, `MinLen`, `MaxLen`, `Range`, `OneOf`, `Custom`.
- **Boolean Inspection Helpers:** `IsEmail(s)`, `IsURL(s)`, `IsUUID(s)`, `IsIP(s)`, `IsJSON(s)`, `IsAlpha(s)`, `IsAlphanumeric(s)`.
- **Compiled Tag Cache:** `validx.Struct` compiles `validate:"..."` tags only once per type (`sync.RWMutex` cache).
- **Slice of Structs Validation:** Recursively validates struct slices producing clean indexed error keys like `items[0].name`, `items[1].count`.
- **JSON-Ready `ValidationErrors`:** Marshals directly to `{"errors": {"email": "must be a valid email address"}}`.

---

## Quick Start

### 1. Fluent Mode (Zero Reflection)

```go
v := validx.New()
v.Check("email", validx.Required(req.Email), validx.Email(req.Email))
v.Check("ip", validx.IP(req.IP))
v.Check("age", validx.Range(req.Age, 18, 120))
v.Check("role", validx.OneOf(req.Role, "user", "admin"))

if err := v.Err(); err != nil {
	httpx.WriteJSON(w, http.StatusUnprocessableEntity, err)
	return
}
```

### 2. Struct Tag Mode & Slice of Structs

```go
type OrderItem struct {
	Name  string `json:"name" validate:"required,min=2"`
	Count int    `json:"count" validate:"min=1"`
}

type CreateOrder struct {
	Email string      `json:"email" validate:"required,email"`
	Items []OrderItem `json:"items"`
}

if err := validx.Struct(&req); err != nil {
	// Error fields will be formatted like "email" and "items[1].name"
	httpx.WriteJSON(w, http.StatusUnprocessableEntity, err)
	return
}
```

---

## Supported Rules & Tags

| Fluent Rule | Struct Tag | Description |
| :--- | :--- | :--- |
| `Required(s)` | `required` | Non-empty string (trimmed), non-zero int, or non-empty slice |
| `Email(s)` / `IsEmail(s)` | `email` | Fast zero-regex email validation |
| `URL(s)` / `IsURL(s)` | `url` | Valid `http` / `https` URL with host |
| `UUID(s)` / `IsUUID(s)` | `uuid` | Fast $O(1)$ `8-4-4-4-12` UUID format check |
| `IP(s)` / `IsIP(s)` | `ip` | Valid IPv4 or IPv6 address (`netip.ParseAddr`) |
| `JSON(s)` / `IsJSON(s)` | `json` | Valid JSON payload check |
| `Alpha(s)` / `IsAlpha(s)` | `alpha` | Letters only |
| `Alphanumeric(s)` | `alphanumeric` | Letters and numbers |
| `MinLen(s, n)` / `MaxLen(s, n)` | `min=n` / `max=n` | UTF-8 rune length, numeric bounds, or slice length |
| `Range(val, min, max)` | `min=a,max=b` | Inclusive numeric range |
| `OneOf(val, a, b...)` | `oneof=a b` | Value must match one of the allowed options |
| `Custom(ok, msg)` | — | Any custom boolean business rule |
