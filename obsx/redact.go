package obsx

import (
	"io"
	"log/slog"
	"os"
	"strings"
)

const RedactedValue = "[REDACTED]"

var defaultSensitiveKeys = []string{
	"password",
	"passwd",
	"secret",
	"token",
	"api_key",
	"apikey",
	"authorization",
	"cookie",
	"set-cookie",
	"jwt",
	"private_key",
	"access_token",
	"refresh_token",
	"client_secret",
}

type loggerConfig struct {
	level         slog.Level
	jsonFormat    bool
	sensitiveKeys map[string]struct{}
}

// LoggerOption configures a secret-redacting slog.Logger.
type LoggerOption func(*loggerConfig)

// WithLogLevel sets the minimum log level (default slog.LevelInfo).
func WithLogLevel(lvl slog.Level) LoggerOption {
	return func(c *loggerConfig) {
		c.level = lvl
	}
}

// WithJSONFormat toggles JSON vs text output (default true).
func WithJSONFormat(enabled bool) LoggerOption {
	return func(c *loggerConfig) {
		c.jsonFormat = enabled
	}
}

// WithSensitiveKeys adds custom keys (case-insensitive substring match) to redact in logs.
func WithSensitiveKeys(keys ...string) LoggerOption {
	return func(c *loggerConfig) {
		for _, k := range keys {
			k = strings.ToLower(strings.TrimSpace(k))
			if k != "" {
				c.sensitiveKeys[k] = struct{}{}
			}
		}
	}
}

// NewRedactingLogger creates a structured *slog.Logger that automatically masks sensitive
// attributes (passwords, tokens, API keys, authorization headers, Bearer strings).
func NewRedactingLogger(w io.Writer, opts ...LoggerOption) *slog.Logger {
	if w == nil {
		w = os.Stdout
	}
	cfg := loggerConfig{
		level:         slog.LevelInfo,
		jsonFormat:    true,
		sensitiveKeys: make(map[string]struct{}, len(defaultSensitiveKeys)),
	}
	for _, k := range defaultSensitiveKeys {
		cfg.sensitiveKeys[k] = struct{}{}
	}
	for _, opt := range opts {
		if opt != nil {
			opt(&cfg)
		}
	}

	handlerOpts := &slog.HandlerOptions{
		Level: cfg.level,
		ReplaceAttr: func(_ []string, a slog.Attr) slog.Attr {
			if isSensitiveKey(a.Key, cfg.sensitiveKeys) {
				return slog.String(a.Key, RedactedValue)
			}
			if a.Value.Kind() == slog.KindString {
				v := a.Value.String()
				if strings.HasPrefix(strings.ToLower(strings.TrimSpace(v)), "bearer ") {
					return slog.String(a.Key, "Bearer "+RedactedValue)
				}
			}
			return a
		},
	}

	if cfg.jsonFormat {
		return slog.New(slog.NewJSONHandler(w, handlerOpts))
	}
	return slog.New(slog.NewTextHandler(w, handlerOpts))
}

func isSensitiveKey(key string, keys map[string]struct{}) bool {
	lower := strings.ToLower(key)
	if _, exact := keys[lower]; exact {
		return true
	}
	for k := range keys {
		if strings.Contains(lower, k) {
			return true
		}
	}
	return false
}
