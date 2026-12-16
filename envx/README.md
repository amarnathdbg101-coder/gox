# `envx` — Fast, Safe `.env` & Typed Configuration

A zero-dependency Go package for loading `.env` files and reading typed environment variables.

---

## The Problem

1. **Dependency Bloat:** Heavy config libraries pull in 20–40+ extra packages just to read `.env` files.
2. **Parsing Bugs:** Naive `strings.Split(line, "=")` breaks connection strings (`postgres://...?a=1&b=2`), mishandles inline `#` comments, or fails on multiline quotes and Windows `\r\n` / UTF-8 BOM.
3. **Secret Leakage:** Printing a config struct with `fmt.Println` or `slog.Info` accidentally leaks `DB_PASSWORD` or `JWT_SECRET` into production logs.
4. **Precedence Mistakes:** In production (Docker/Kubernetes), OS environment variables must override `.env` files, not the other way around.
5. **Silent Failures:** Missing or invalid config values are often discovered only when a user hits an endpoint, instead of failing fast at startup.

## The Solution

- **Streaming `.env` Parser:** Uses `bufio.Reader` + `strings.Cut` to safely handle `export`, quotes, escapes, multiline values, BOM, and inline comments.
- **`envx.Secret` Type:** Automatically masks values as `"[REDACTED]"` in `fmt`, `slog`, and `json.Marshal`. You only see the real value when you explicitly call `.Reveal()`.
- **Hybrid API:** Use **Generics** (`envx.Get[int]("PORT", 8080)`) for quick lookups or **Struct Binding** (`envx.Load(&cfg)`) for full app configs.
- **Fail-Fast Validation:** Reports **all** missing or invalid fields in one error at startup.
- **Safe Precedence:** `OS Env > later .env files > earlier .env files > struct default tag`.

---

## Quick Start

### 1. Quick Lookups (Generics)

```go
_ = envx.LoadFile() // Loads ".env" if present; skips silently if missing

port := envx.Get("PORT", 8080)                 // int (defaults to 8080)
debug := envx.Get("DEBUG", false)              // bool
timeout := envx.Get("TIMEOUT", 5*time.Second)  // time.Duration
hosts := envx.Get[[]string]("HOSTS", nil)      // comma-separated list
apiKey := envx.Must[envx.Secret]("API_KEY")    // panics at startup if missing
```

### 2. Production Struct Config (`Load` / `MustLoad`)

```go
type DBConfig struct {
	Host string      `env:"HOST,required"`
	Pass envx.Secret `env:"PASS,required"`
}

type AppConfig struct {
	Port    uint16        `env:"PORT" default:"8080"`
	Timeout time.Duration `env:"TIMEOUT" default:"5s"`
	DB      DBConfig      `envPrefix:"DB_"` // Reads DB_HOST and DB_PASS
}

var cfg AppConfig
envx.MustLoad(&cfg, envx.WithFile(".env", ".env.local"))

fmt.Println(cfg.DB.Pass)          // Output: [REDACTED]
realPass := cfg.DB.Pass.Reveal()  // Actual password when needed
```

### 3. Parse `.env` Without Touching Global OS Env

```go
values, err := envx.ParseFile(".env.test") // Like Python's dotenv_values()
```

---

## Options & Reference

| Option / Function | What It Does |
| :--- | :--- |
| `envx.WithFile(paths...)` | Load one or more `.env` files in order (later files override earlier ones) |
| `envx.WithRequiredFile()` | Return an error if the `.env` file does not exist (default: skip missing files) |
| `envx.WithOverload()` | Allow `.env` values to overwrite existing OS environment variables |
| `envx.WithPrefix("APP_")` | Prepend a global prefix to all struct `env` tags |
| `envx.Get[T](key, fallback)` | Read typed env var with safe fallback |
| `envx.GetE[T](key)` | Read typed env var and return `(T, error)` |
| `envx.Must[T](key)` | Read typed env var or panic with an exact error |
| `envx.Load(&cfg, opts...)` | Load `.env` files and bind + validate struct |
| `envx.MustLoad(&cfg, opts...)` | Same as `Load`, panics on error |
| `envx.ParseFile(path)` | Parse `.env` into `map[string]string` without `os.Setenv` |
