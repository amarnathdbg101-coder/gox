# `envx` — Fast, Safe `.env` & Typed Configuration

A zero-dependency Go package for loading `.env` files and reading typed environment variables (`github.com/amarnathdbg101-coder/gox/envx`).

---

## Features & Highlights

- **Streaming `.env` Parser:** Uses `bufio.Reader` + `strings.Cut` to safely handle `export`, quotes, escapes, multiline values, BOM, and inline comments without regex overhead.
- **Leak-Proof `envx.Secret` Type:** Automatically masks values as `"[REDACTED]"` in `fmt`, `slog`, `json.Marshal`, and `text.Marshal`. Implements `json.Unmarshaler` and `encoding.TextUnmarshaler` for safe config loading.
- **Generic Lookups:** `envx.Get[T]`, `envx.GetE[T]`, and `envx.Must[T]` support `string`, `int`, `int64`, `float64`, `bool`, `time.Duration`, `Secret`, and typed slices (`[]string`, `[]int`, `[]int64`, `[]float64`, `[]bool`).
- **Struct Tag Binding & Validation:** Bind environment variables to struct fields with `default:`, `required:`, `envPrefix:`, `envDivider:";"`, and `map[string]string` support (`TAGS="k1:v1,k2:v2"`).
- **Fail-Fast Multi-Error Report:** Accumulates and reports all missing or invalid fields in a single error message at startup.
- **Precedence Rule:** `OS Env > later .env files > earlier .env files > struct default tag`.

---

## Quick Start

### 1. Generic Lookups

```go
_ = envx.LoadFile() // Reads ".env" if present

port := envx.Get("PORT", 8080)                  // int
debug := envx.Get("DEBUG", false)               // bool
ports := envx.Get[[]int]("ALLOWED_PORTS", nil)  // []int
apiKey := envx.Must[envx.Secret]("API_KEY")     // panics if missing
```

### 2. Production Struct Config

```go
type AppConfig struct {
	Port     uint16            `env:"PORT" default:"8080"`
	Timeout  time.Duration     `env:"TIMEOUT" default:"5s"`
	Pass     envx.Secret       `env:"DB_PASS,required"`
	Allowed  []string          `env:"ALLOWED_HOSTS" envDivider:";"`
	Metadata map[string]string `env:"METADATA"`
}

var cfg AppConfig
envx.MustLoad(&cfg, envx.WithFile(".env", ".env.local"))

fmt.Println(cfg.Pass)          // Output: [REDACTED]
realPass := cfg.Pass.Reveal()  // Actual password when needed
```

### 3. Parse `.env` & Bind Without Mutating OS Env (Recommended for Tests)

```go
// Parse single or multiple files into a map without touching os.Setenv:
values, err := envx.ParseFile(".env.test")
merged, err := envx.ParseFiles(envx.WithFile(".env", ".env.local"))

// Bind directly from map into a struct:
var cfg AppConfig
err = envx.BindMap(&cfg, merged)
```

### Important Behavior Notes

- **`WithRequiredFile()` applies to every listed file:** If you pass `envx.WithFile(".env", ".env.local")` with `envx.WithRequiredFile()`, an error is returned if *either* `.env` or `.env.local` is missing.
- **Repeated `LoadFile()` calls:** By default, `LoadFile` skips keys already set in the OS environment (`os.LookupEnv`). If you edit `.env` at runtime and call `LoadFile` again, pass `envx.WithOverload()` so updated values overwrite the ones set by the first call.
- **Atomic Updates:** `LoadFile` merges all files first, sorts keys deterministically, and rolls back any modified keys if `os.Setenv` fails mid-way.
