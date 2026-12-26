# `jsonx` — Fast JSON Path Extractor & Redactor

A zero-dependency JSON utility library for Go featuring **structless JSON path extractions** (`data.user.id`) and **sensitive field redaction for logging** (`github.com/amarnathdbg101-coder/gox/jsonx`).

---

## 🚀 Complete Feature & Method Reference

### 1. Structless Path Extraction (`GetString`, `GetInt`, `GetBool`)
```go
jsonBytes := []byte(`{
	"data": {
		"user": {"id": "usr_123", "age": 28},
		"items": ["apple", "banana"]
	}
}`)

// Extract string, int, bool without defining a 50-line Go struct!
userID := jsonx.GetString(jsonBytes, "data.user.id")   // "usr_123"
userAge := jsonx.GetInt(jsonBytes, "data.user.age")     // 28
item := jsonx.GetString(jsonBytes, "data.items.0")     // "apple"
```

### 2. Sensitive Field Redactor (`Mask`, `MaskString`)
```go
rawJSON := `{
	"user": "amarnath",
	"password": "my_secret_password",
	"credit_card": "4111-2222-3333-4444"
}`

// Redacts sensitive fields directly in JSON payload before writing to logs
cleanJSON := jsonx.MaskString(rawJSON, "password", "credit_card")
// Output: {"credit_card":"[REDACTED]","password":"[REDACTED]","user":"amarnath"}
```

---

## 📋 API Function & Option Cheat Sheet

| Function / Method | Description |
| :--- | :--- |
| `jsonx.Get(data, path)` | Returns raw `[]byte` of JSON value at dot-separated path (e.g. `"data.user.id"`) |
| `jsonx.GetString(data, path)` | Extracts `string` value at dot-separated path |
| `jsonx.GetInt(data, path)` | Extracts `int64` value at dot-separated path |
| `jsonx.GetFloat(data, path)` | Extracts `float64` value at dot-separated path |
| `jsonx.GetBool(data, path)` | Extracts `bool` value at dot-separated path |
| `jsonx.Mask(data, keys...)` | Redacts specified sensitive keys in JSON `[]byte` payload |
| `jsonx.MaskString(jsonStr, keys...)` | Redacts specified sensitive keys in JSON `string` payload |
