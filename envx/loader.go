package envx

import (
	"errors"
	"fmt"
	"os"
	"slices"
)

// loadOptions Load aur LoadFile ke behavior ko configure karta hai.
type loadOptions struct {
	files        []string
	requiredFile bool
	overload     bool
	prefix       string
}

// Option functional option type hai jo Load behavior customize karta hai.
type Option func(*loadOptions)

// WithFile batata hai ki kaunsi .env file(s) load karni hain (default: ".env").
func WithFile(paths ...string) Option {
	return func(o *loadOptions) {
		o.files = append(o.files, paths...)
	}
}

// WithRequiredFile requires every file configured via WithFile(...) to exist.
// For example, WithFile(".env", ".env.local") + WithRequiredFile() returns an error if either file is missing.
// By default, missing files are skipped (Docker/Production friendly).
func WithRequiredFile() Option {
	return func(o *loadOptions) {
		o.requiredFile = true
	}
}

// WithOverload causes LoadFile/Load to overwrite existing OS environment variables.
// Note: Repeated LoadFile calls without WithOverload will keep values set by the first call
// because those keys are now present in the OS environment.
func WithOverload() Option {
	return func(o *loadOptions) {
		o.overload = true
	}
}

// WithPrefix saare struct fields ke env keys ke aage ek common prefix (e.g. "APP_") jodta hai.
func WithPrefix(prefix string) Option {
	return func(o *loadOptions) {
		o.prefix = prefix
	}
}

// ParseFile ek .env file ko parse karke map[string]string return karta hai,
// bina global OS environment variables ko change kiye (Python ke dotenv_values jaisa).
func ParseFile(path string) (map[string]string, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, fmt.Errorf("envx: open %q: %w", path, err)
	}
	defer func() { _ = f.Close() }()

	parsed, err := Parse(f)
	if err != nil {
		return nil, fmt.Errorf("envx: parse %q: %w", path, err)
	}
	return parsed, nil
}

// ParseFiles parses and merges one or more .env files in order into a map[string]string
// without mutating the global OS environment. Later files override earlier ones.
func ParseFiles(opts ...Option) (map[string]string, error) {
	cfg := buildOptions(opts...)
	merged := make(map[string]string)

	for _, path := range cfg.files {
		parsed, err := ParseFile(path)
		if err != nil {
			if errors.Is(err, os.ErrNotExist) && !cfg.requiredFile {
				continue
			}
			return nil, err
		}
		for k, v := range parsed {
			merged[k] = v
		}
	}
	return merged, nil
}

// LoadFile .env file(s) ko parse karke OS environment me load karta hai.
func LoadFile(opts ...Option) error {
	cfg := buildOptions(opts...)
	return applyFiles(cfg)
}

// Load .env file(s) ko load karta hai aur agar target non-nil struct pointer ho toh use bind + validate karta hai.
// Python-style easy usage: envx.Load(&cfg) ya sirf envx.Load(nil).
func Load(target any, opts ...Option) error {
	cfg := buildOptions(opts...)
	if err := applyFiles(cfg); err != nil {
		return err
	}
	if target == nil {
		return nil
	}
	return bindStruct(target, cfg.prefix)
}

// MustLoad Load() jaisa hi hai, lekin error aane par startup par hi panic karta hai.
func MustLoad(target any, opts ...Option) {
	if err := Load(target, opts...); err != nil {
		panic(err)
	}
}

func buildOptions(opts ...Option) loadOptions {
	cfg := loadOptions{}
	for _, opt := range opts {
		if opt != nil {
			opt(&cfg)
		}
	}
	if len(cfg.files) == 0 {
		cfg.files = []string{".env"}
	}
	return cfg
}

func applyFiles(cfg loadOptions) error {
	merged, err := ParseFiles(WithFile(cfg.files...), func(o *loadOptions) {
		o.requiredFile = cfg.requiredFile
	})
	if err != nil {
		return err
	}
	if len(merged) == 0 {
		return nil
	}

	keys := make([]string, 0, len(merged))
	for k := range merged {
		keys = append(keys, k)
	}
	slices.Sort(keys)

	type envBackup struct {
		key     string
		prevVal string
		existed bool
	}
	applied := make([]envBackup, 0, len(keys))

	for _, k := range keys {
		prevVal, existed := os.LookupEnv(k)
		// Default rule: OS Env > .env files (unless WithOverload() is set).
		if !cfg.overload && existed {
			continue
		}
		if err := os.Setenv(k, merged[k]); err != nil {
			// Roll back any keys already updated in this call so OS env is never partially modified.
			for i := len(applied) - 1; i >= 0; i-- {
				b := applied[i]
				if b.existed {
					_ = os.Setenv(b.key, b.prevVal)
				} else {
					_ = os.Unsetenv(b.key)
				}
			}
			return fmt.Errorf("envx: setenv %q: %w", k, err)
		}
		applied = append(applied, envBackup{key: k, prevVal: prevVal, existed: existed})
	}
	return nil
}
