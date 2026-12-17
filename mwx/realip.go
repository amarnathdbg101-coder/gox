package mwx

import (
	"context"
	"net"
	"net/http"
	"net/netip"
	"strings"
)

type realIPConfig struct {
	trustedProxies []netip.Prefix
	headers        []string
}

// RealIPOption RealIP middleware ko configure karta hai.
type RealIPOption func(*realIPConfig)

// WithTrustedProxies trusted proxy IPs ya CIDRs (e.g. "10.0.0.0/8", "127.0.0.1/32") set karta hai.
// Security rule: Sirf jab request trusted proxy se aaye tabhi X-Forwarded-For / X-Real-IP headers maane jayenge.
func WithTrustedProxies(cidrs ...string) RealIPOption {
	return func(c *realIPConfig) {
		for _, raw := range cidrs {
			if p, err := netip.ParsePrefix(raw); err == nil {
				c.trustedProxies = append(c.trustedProxies, p)
				continue
			}
			if addr, err := netip.ParseAddr(raw); err == nil {
				c.trustedProxies = append(c.trustedProxies, netip.PrefixFrom(addr, addr.BitLen()))
			}
		}
	}
}

// WithRealIPHeaders custom proxy headers ka check order set karta hai (default: CF-Connecting-IP, X-Real-IP, X-Forwarded-For).
func WithRealIPHeaders(headers ...string) RealIPOption {
	return func(c *realIPConfig) {
		if len(headers) > 0 {
			c.headers = headers
		}
	}
}

// GetRealIP context se verified client IP return karta hai.
func GetRealIP(ctx context.Context) string {
	if ctx == nil {
		return ""
	}
	ip, _ := ctx.Value(realIPKey).(string)
	return ip
}

// RealIP spoofing-safe client IP nikal kar context me store karta hai.
func RealIP(opts ...RealIPOption) Middleware {
	cfg := realIPConfig{
		headers: []string{"CF-Connecting-IP", "X-Real-IP", "X-Forwarded-For"},
	}
	for _, opt := range opts {
		if opt != nil {
			opt(&cfg)
		}
	}

	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			clientIP := extractRemoteIP(r.RemoteAddr)

			if len(cfg.trustedProxies) > 0 && isTrustedProxy(clientIP, cfg.trustedProxies) {
				for _, h := range cfg.headers {
					if val := r.Header.Get(h); val != "" {
						// X-Forwarded-For me pehla valid IP client hota hai
						first, _, _ := strings.Cut(val, ",")
						candidate := strings.TrimSpace(first)
						if addr, err := netip.ParseAddr(candidate); err == nil {
							clientIP = addr.String()
							break
						}
					}
				}
			}

			ctx := context.WithValue(r.Context(), realIPKey, clientIP)
			next.ServeHTTP(w, r.WithContext(ctx))
		})
	}
}

func extractRemoteIP(remoteAddr string) string {
	host, _, err := net.SplitHostPort(remoteAddr)
	if err == nil {
		return host
	}
	return remoteAddr
}

func isTrustedProxy(ipStr string, prefixes []netip.Prefix) bool {
	addr, err := netip.ParseAddr(ipStr)
	if err != nil {
		return false
	}
	for _, p := range prefixes {
		if p.Contains(addr) {
			return true
		}
	}
	return false
}
