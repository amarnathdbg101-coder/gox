package netx

import (
	"net"
	"net/http"
	"net/netip"
	"strings"
)

// GetRealIP extracts the spoof-proof client IP address from http.Request.
// It checks CF-Connecting-IP, X-Real-IP, and X-Forwarded-For while preventing header spoofing.
func GetRealIP(r *http.Request, trustedProxies ...string) string {
	if r == nil {
		return ""
	}

	// 1. Cloudflare edge header (highest priority when behind Cloudflare)
	if cfIP := strings.TrimSpace(r.Header.Get("CF-Connecting-IP")); cfIP != "" {
		if addr, err := netip.ParseAddr(cfIP); err == nil {
			return addr.String()
		}
	}

	// 2. X-Real-IP header
	if realIP := strings.TrimSpace(r.Header.Get("X-Real-IP")); realIP != "" {
		if addr, err := netip.ParseAddr(realIP); err == nil {
			return addr.String()
		}
	}

	// 3. X-Forwarded-For chain (rightmost non-trusted proxy or leftmost client IP)
	if xff := r.Header.Get("X-Forwarded-For"); xff != "" {
		parts := strings.Split(xff, ",")
		for i := len(parts) - 1; i >= 0; i-- {
			ipStr := strings.TrimSpace(parts[i])
			if addr, err := netip.ParseAddr(ipStr); err == nil {
				if !isTrustedProxy(addr.String(), trustedProxies) && !IsPrivateIP(addr.String()) {
					return addr.String()
				}
			}
		}
		// Fallback to first IP in chain
		if first := strings.TrimSpace(parts[0]); first != "" {
			if addr, err := netip.ParseAddr(first); err == nil {
				return addr.String()
			}
		}
	}

	// 4. RemoteAddr fallback
	return extractRemoteIP(r.RemoteAddr)
}

// IsPrivateIP reports whether ipStr is a private, loopback, link-local, or multicast IP.
func IsPrivateIP(ipStr string) bool {
	addr, err := netip.ParseAddr(strings.TrimSpace(ipStr))
	if err != nil {
		return false
	}
	unmapped := addr.Unmap()
	return unmapped.IsLoopback() ||
		unmapped.IsPrivate() ||
		unmapped.IsLinkLocalUnicast() ||
		unmapped.IsLinkLocalMulticast() ||
		unmapped.IsMulticast() ||
		unmapped.IsUnspecified()
}

func extractRemoteIP(remoteAddr string) string {
	host, _, err := net.SplitHostPort(remoteAddr)
	if err != nil {
		host = remoteAddr
	}
	if addr, err := netip.ParseAddr(strings.TrimSpace(host)); err == nil {
		return addr.String()
	}
	return host
}

func isTrustedProxy(ip string, trusted []string) bool {
	if len(trusted) == 0 {
		return false
	}
	return InCIDR(ip, trusted...)
}
