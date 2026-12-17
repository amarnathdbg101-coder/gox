# `validx` — Fast, Zero-Regex Input & Struct Validator

A zero-dependency Go validation package with **two easy modes**:
1. **Fluent Builder (`validx.New()`):** Zero reflection, zero regex, maximum speed.
2. **Struct Tags (`validx.Struct(&req)`):** Python/Pydantic-style tags with **cached tag compilation** and automatic `json` field names.

---

## The Problem

1. **Heavy Validation Libraries:** Popular validators pull in large dependency trees, parse tag strings on every HTTP request, and use slow `regexp` checks.
2. **Ugly Error Keys:** Returning Go struct field names (`User.Email`) instead of JSON names (`email`) forces frontend apps (Flutter/React) to write extra mapping code.

## The Solution

- **Zero-Regex Rules:** `Email`, `UUID`, `URL`, `Required`, `MinLen`, `MaxLen`, `Range`, `OneOf`, `Custom` run in $O(L)$ / $O(1)$ without `regexp`.
- **Compiled Tag Cache:** `validx.Struct` parses `validate:"..."` tags **only once per struct type** (`sync.RWMutex` cache).
- **JSON-Ready `ValidationErrors`:** Marshals directly to `{"errors": {"email": "must be a valid email address"}}`.

---

## Quick Start

### 1. Fluent Mode (Zero Reflection)

```go
v := validx.New()
v.Check("email", validx.Required(req.Email), validx.Email(req.Email))
v.Check("age", validx.Range(req.Age, 18, 120))
v.Check("role", validx.OneOf(req.Role, "user", "admin"))

if err := v.Err(); err != nil {
	httpx.WriteJSON(w, http.StatusUnprocessableEntity, err)
	return
}
```

### 2. Struct Tag Mode

```go
type CreateUser struct {
	Email string `json:"email" validate:"required,email"`
	Age   int    `json:"age" validate:"min=18,max=120"`
	Role  string `json:"role" validate:"oneof=user admin"`
}

if err := validx.Struct(&req); err != nil {
	httpx.WriteJSON(w, http.StatusUnprocessableEntity, err)
	return
}
```

---

## Supported Rules & Tags

| Fluent Rule | Struct Tag | Description |
| :--- | :--- | :--- |
| `Required(s)` | `required` | Non-empty string (trimmed), non-zero int, or non-empty slice |
| `Email(s)` | `email` | Fast zero-regex email validation |
| `URL(s)` | `url` | Valid `http` / `https` URL with host |
| `UUID(s)` | `uuid` | Fast $O(1)$ `8-4-4-4-12` UUID format check |
| `MinLen(s, n)` / `MaxLen(s, n)` | `min=n` / `max=n` | UTF-8 rune length, numeric bounds, or slice length |
| `Range(val, min, max)` | `min=a,max=b` | Inclusive numeric range |
| `OneOf(val, a, b...)` | `oneof=a b` | Value must match one of the allowed options |
| `Custom(ok, msg)` | — | Any custom boolean business rule |
