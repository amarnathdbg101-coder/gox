# `envx` — Fast, Safe `.env` & Typed Configuration

A zero-dependency Go package for loading `.env` files and reading type-safe environment variables with zero secret leakage (`github.com/amarnathdbg101-coder/gox/envx`).

---

## 🚀 Complete Feature & Method Reference

### 1. Generic Lookups (`Get`, `GetE`, `Must`)
```go
port := envx.Get("PORT", 8080)                  // int
debug := envx.Get("DEBUG", false)               // bool
timeout := envx.Get("TIMEOUT", 5 * time.Second) // time.Duration
hosts := envx.Get[[]string]("HOSTS", nil)       // []string
ints := envx.Get[[]int]("PORTS", nil)           // []int

// Safe error returning lookup
val, err := envx.GetE[int]("PORT")

// Panics at startup if missing
apiKey := envx.Must[envx.Secret]("API_KEY")
```

### 2. Struct Tag Binding & Validation (`Load`)
```go
type DBConfig struct {
	Host string      `env:"HOST,required"`
	Pass envx.Secret `env:"PASS,required"`
}

type AppConfig struct {
	Port     uint16            `env:"PORT" default:"8080"`
	Timeout  time.Duration     `env:"TIMEOUT" default:"5s"`
	Allowed  []string          `env:"ALLOWED" envDivider:";"`
	Metadata map[string]string `env:"METADATA"`
	DB       DBConfig          `envPrefix:"DB_"`
}

var cfg AppConfig
err := envx.Load(&cfg, 
	envx.WithFile(".env", ".env.local"),
	envx.WithOverload(),
	envx.WithRequiredFile(),
)
```

### 3. Leak-Proof `envx.Secret` Type
```go
sec := envx.NewSecret("super-secret-jwt-key")
fmt.Println(sec) // Output: [REDACTED]
slog.Info("config", "secret", sec) // Output: [REDACTED]
raw := sec.Reveal() // Reveals raw secret only when needed
```

---

## 📋 API Function & Option Cheat Sheet

| Function / Option | Description |
| :--- | :--- |
| `envx.Get[T](key, fallback)` | Reads typed env var with safe fallback (supports strings, ints, bools, durations, slices) |
| `envx.GetE[T](key)` | Reads typed env var returning `(T, error)` |
| `envx.Must[T](key)` | Reads typed env var or panics |
| `envx.Load(&cfg, opts...)` | Binds and validates struct from `.env` and OS environment |
| `envx.MustLoad(&cfg, opts...)` | Same as `Load`, panics on validation error |
| `envx.Parse(reader)` | Parses `.env` reader into `map[string]string` |
| `envx.ParseFile(path)` | Parses `.env` file without modifying global `os.Setenv` |
| `envx.WithFile(paths...)` | Load multiple `.env` files in order |
| `envx.WithOverload()` | Allows `.env` values to overwrite existing OS env vars |
| `envx.WithRequiredFile()` | Fails if `.env` file does not exist |
