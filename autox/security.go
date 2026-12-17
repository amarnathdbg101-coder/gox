package autox

import (
	"context"
	"fmt"
	"net"
	"net/netip"
	"net/url"
	"strings"
	"time"
)

// ValidateURL check karta hai ki URL safe http/https ho aur koi SSRF (file://, localhost,
// private network, ya cloud metadata 169.254.169.254) attack na kare.
func ValidateURL(rawURL string, allowPrivate bool) error {
	if rawURL == "" {
		return fmt.Errorf("autox: url cannot be empty")
	}

	u, err := url.Parse(rawURL)
	if err != nil {
		return fmt.Errorf("autox: invalid url %q: %w", rawURL, err)
	}

	scheme := strings.ToLower(u.Scheme)
	if scheme != "http" && scheme != "https" {
		return fmt.Errorf("autox: blocked unsafe scheme %q (only http/https allowed)", u.Scheme)
	}

	host := u.Hostname()
	if host == "" {
		return fmt.Errorf("autox: url missing host: %q", rawURL)
	}

	if allowPrivate {
		return nil
	}

	if strings.EqualFold(host, "localhost") || strings.HasSuffix(strings.ToLower(host), ".local") {
		return fmt.Errorf("autox: blocked local host %q (SSRF protection)", host)
	}

	// Agar host direct IP hai toh turant check karein (IPv4-mapped IPv6 unmap karke)
	if addr, err := netip.ParseAddr(host); err == nil {
		unmapped := addr.Unmap()
		if isBlockedIP(unmapped) {
			return fmt.Errorf("autox: blocked private/reserved IP %q (SSRF protection)", unmapped.String())
		}
		return nil
	}

	// Hostname resolve karke saare IPs verify karein (bounded 3s DNS timeout)
	dnsCtx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	ips, err := net.DefaultResolver.LookupIPAddr(dnsCtx, host)
	if err != nil {
		return fmt.Errorf("autox: resolve host %q: %w", host, err)
	}
	for _, ip := range ips {
		if addr, ok := netip.AddrFromSlice(ip.IP); ok {
			unmapped := addr.Unmap()
			if isBlockedIP(unmapped) {
				return fmt.Errorf("autox: host %q resolved to blocked IP %q (SSRF protection)", host, unmapped.String())
			}
		}
	}
	return nil
}

func isBlockedIP(addr netip.Addr) bool {
	return addr.IsLoopback() ||
		addr.IsPrivate() ||
		addr.IsLinkLocalUnicast() ||
		addr.IsLinkLocalMulticast() ||
		addr.IsMulticast() ||
		addr.IsUnspecified()
}
