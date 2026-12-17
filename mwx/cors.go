package mwx

import (
	"net/http"
	"strconv"
	"strings"
	"time"
)

type corsConfig struct {
	allowedOrigins   []string
	allowOriginFunc  func(r *http.Request, origin string) bool
	allowedMethods   string
	allowedHeaders   string
	exposedHeaders   string
	allowCredentials bool
	maxAgeSeconds    string
}

// CORSOption CORS middleware ko customize karta hai.
type CORSOption func(*corsConfig)

// WithAllowedOrigins allowed origins list set karta hai (default: "*").
func WithAllowedOrigins(origins ...string) CORSOption {
	return func(c *corsConfig) {
		if len(origins) > 0 {
			c.allowedOrigins = origins
		}
	}
}

// WithAllowOriginFunc dynamic origin validation ke liye custom function set karta hai (e.g. subdomains/DB).
func WithAllowOriginFunc(fn func(r *http.Request, origin string) bool) CORSOption {
	return func(c *corsConfig) {
		c.allowOriginFunc = fn
	}
}

// WithAllowedMethods allowed HTTP methods set karta hai.
func WithAllowedMethods(methods ...string) CORSOption {
	return func(c *corsConfig) {
		if len(methods) > 0 {
			c.allowedMethods = strings.Join(methods, ", ")
		}
	}
}

// WithAllowedHeaders allowed request headers set karta hai.
func WithAllowedHeaders(headers ...string) CORSOption {
	return func(c *corsConfig) {
		if len(headers) > 0 {
			c.allowedHeaders = strings.Join(headers, ", ")
		}
	}
}

// WithExposedHeaders browser JS ko readable response headers expose karta hai.
func WithExposedHeaders(headers ...string) CORSOption {
	return func(c *corsConfig) {
		c.exposedHeaders = strings.Join(headers, ", ")
	}
}

// WithAllowCredentials cookies/Authorization credentials allow karta hai.
// Security rule: Isse wildcard "*" origin ke saath use nahi kiya ja sakta.
func WithAllowCredentials() CORSOption {
	return func(c *corsConfig) {
		c.allowCredentials = true
	}
}

// WithCORSMaxAge preflight (OPTIONS) cache duration set karta hai (default: 12h).
func WithCORSMaxAge(d time.Duration) CORSOption {
	return func(c *corsConfig) {
		if d > 0 {
			c.maxAgeSeconds = strconv.Itoa(int(d.Seconds()))
		}
	}
}

// CORS preflight (OPTIONS) aur cross-origin headers ko safely handle karta hai.
func CORS(opts ...CORSOption) Middleware {
	cfg := corsConfig{
		allowedOrigins: []string{"*"},
		allowedMethods: "GET, POST, PUT, PATCH, DELETE, OPTIONS",
		allowedHeaders: "Accept, Authorization, Content-Type, X-Request-ID",
		maxAgeSeconds:  "43200",
	}
	for _, opt := range opts {
		if opt != nil {
			opt(&cfg)
		}
	}

	allowAll := false
	originSet := make(map[string]struct{}, len(cfg.allowedOrigins))
	for _, o := range cfg.allowedOrigins {
		if o == "*" {
			allowAll = true
		}
		originSet[strings.ToLower(o)] = struct{}{}
	}

	// Browser security spec: Allow-Origin: * + Allow-Credentials: true invalid aur unsafe hai!
	if cfg.allowCredentials && allowAll && cfg.allowOriginFunc == nil {
		panic("mwx: CORS cannot combine WithAllowCredentials() with wildcard '*' origin")
	}

	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			origin := r.Header.Get("Origin")
			if origin == "" {
				next.ServeHTTP(w, r)
				return
			}

			w.Header().Add("Vary", "Origin")

			allowed := false
			if cfg.allowOriginFunc != nil {
				allowed = cfg.allowOriginFunc(r, origin)
			} else if allowAll {
				allowed = true
			} else {
				_, allowed = originSet[strings.ToLower(origin)]
			}

			if !allowed {
				if r.Method == http.MethodOptions {
					w.WriteHeader(http.StatusForbidden)
					return
				}
				next.ServeHTTP(w, r)
				return
			}

			if allowAll && !cfg.allowCredentials && cfg.allowOriginFunc == nil {
				w.Header().Set("Access-Control-Allow-Origin", "*")
			} else {
				w.Header().Set("Access-Control-Allow-Origin", origin)
			}

			if cfg.allowCredentials {
				w.Header().Set("Access-Control-Allow-Credentials", "true")
			}
			if cfg.exposedHeaders != "" {
				w.Header().Set("Access-Control-Expose-Headers", cfg.exposedHeaders)
			}

			// Preflight request ko yahin short-circuit karein taaki auth/DB hit na ho
			if r.Method == http.MethodOptions {
				w.Header().Add("Vary", "Access-Control-Request-Method")
				w.Header().Add("Vary", "Access-Control-Request-Headers")
				w.Header().Set("Access-Control-Allow-Methods", cfg.allowedMethods)
				w.Header().Set("Access-Control-Allow-Headers", cfg.allowedHeaders)
				if cfg.maxAgeSeconds != "" {
					w.Header().Set("Access-Control-Max-Age", cfg.maxAgeSeconds)
				}
				w.WriteHeader(http.StatusNoContent)
				return
			}

			next.ServeHTTP(w, r)
		})
	}
}
