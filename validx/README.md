# 🎯 `validx` — Fast, Zero-Regex Input & Struct Validator

A zero-dependency Go validation package featuring **fluent builder mode**, **compiled struct tag validation**, and **recursive slice of structs validation** (`github.com/amarnathdbg101-coder/gox/validx`).

---

## 💻 Quick Start Guide

### 1. Struct Tag Validation (Pydantic Style)
```go
type OrderItem struct {
	Name  string `json:"name" validate:"required,min=2"`
	Count int    `json:"count" validate:"min=1"`
}

type CheckoutReq struct {
	Email string      `json:"email" validate:"required,email"`
	IP    string      `json:"ip" validate:"ip"`
	Items []OrderItem `json:"items"`
}

req := CheckoutReq{Email: "aman@example.com", IP: "192.168.1.1"}
if err := validx.Struct(&req); err != nil {
	// Automatically returns clean JSON errors like {"errors": {"items[0].name": "is required"}}
	http.Error(w, err.Error(), http.StatusUnprocessableEntity)
	return
}
```

### 2. Fluent Builder Mode (Zero Reflection)
```go
v := validx.New()
v.Check("email", validx.Required(inputEmail), validx.Email(inputEmail))
v.Check("age", validx.Range(userAge, 18, 120))
v.Check("website", validx.URL(inputURL))

if err := v.Err(); err != nil {
	// Returns map of errors
}
```

---

## 📋 API Cheat Sheet & Supported Rules

| Fluent Rule | Struct Tag | Description |
| :--- | :--- | :--- |
| `Required(s)` | `required` | Non-empty string, non-zero int/float, non-empty slice |
| `Email(s)` / `IsEmail(s)` | `email` | Fast $O(L)$ zero-regex email verification |
| `URL(s)` / `IsURL(s)` | `url` | Valid `http`/`https` URL with host |
| `UUID(s)` / `IsUUID(s)` | `uuid` | Fast $O(1)$ `8-4-4-4-12` UUID format check |
| `IP(s)` / `IsIP(s)` | `ip` | Valid IPv4 or IPv6 address (`netip.ParseAddr`) |
| `JSON(s)` / `IsJSON(s)` | `json` | Valid JSON payload check |
| `MinLen(s, n)` / `MaxLen(s, n)` | `min=n` / `max=n` | UTF-8 rune length or numeric bounds |
| `OneOf(val, a, b...)` | `oneof=a b` | Value must match one of allowed options |
