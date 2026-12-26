# `strx` — Universal String Slugifier, Rune Truncator & Case Converters

A zero-dependency string utilities library for Go featuring **URL slugification**, **UTF-8 multi-byte rune safe truncation**, **case converters** (`snake_case`, `camelCase`, `kebab-case`, `PascalCase`), and **HTML XSS sanitization** (`github.com/amarnathdbg101-coder/gox/strx`).

---

## 🚀 Complete Feature & Method Reference

### 1. URL Slugifier (`Slug`)
```go
// Converts title into clean lowercased hyphenated URL slug
slug := strx.Slug("  My  First   Post!!  ") // "my-first-post"
```

### 2. UTF-8 Rune Safe Truncation (`Truncate`)
```go
// Safely truncates multi-byte UTF-8 strings (Hindi, Emojis, CJK) without rune corruption or crashes
short := strx.Truncate("नमस्ते दुनिया 🚀", 7) // "नमस्ते ..."
```

### 3. Case Converters (`ToSnakeCase`, `ToCamelCase`, `ToKebabCase`, `ToPascalCase`)
```go
snake  := strx.ToSnakeCase("UserID")   // "user_id"
camel  := strx.ToCamelCase("user_id")   // "userId"
kebab  := strx.ToKebabCase("user_id")   // "user-id"
pascal := strx.ToPascalCase("user_id")  // "UserId"
```

### 4. XSS HTML Tag Stripper (`StripHTML`)
```go
// Strips HTML tags for plain text previews & XSS protection
cleanText := strx.StripHTML("<p>Hello <script>alert(1)</script></p>") // "Hello alert(1)"
```

---

## 📋 API Function & Option Cheat Sheet

| Function / Method | Description |
| :--- | :--- |
| `strx.Slug(s)` | Converts string into clean URL slug (`"my-first-post"`) |
| `strx.Truncate(s, maxRunes, ellipsis...)` | Safely truncates UTF-8 multi-byte rune strings without corruption |
| `strx.ToSnakeCase(s)` | Converts string to `snake_case` |
| `strx.ToCamelCase(s)` | Converts string to `camelCase` |
| `strx.ToKebabCase(s)` | Converts string to `kebab-case` |
| `strx.ToPascalCase(s)` | Converts string to `PascalCase` |
| `strx.StripHTML(s)` | Strips HTML tags for XSS protection and plain text extraction |
