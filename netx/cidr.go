package netx

import (
	"net/netip"
	"strings"
)

// InCIDR checks whether ipStr belongs to any of the given cidrRanges in O(1) space.
func InCIDR(ipStr string, cidrRanges ...string) bool {
	if len(cidrRanges) == 0 {
		return false
	}

	addr, err := netip.ParseAddr(strings.TrimSpace(ipStr))
	if err != nil {
		return false
	}
	unmapped := addr.Unmap()

	for _, cidr := range cidrRanges {
		prefix, err := netip.ParsePrefix(strings.TrimSpace(cidr))
		if err != nil {
			continue
		}
		if prefix.Contains(unmapped) {
			return true
		}
	}
	return false
}

// TrustCloudflare returns standard Cloudflare proxy IPv4 CIDR ranges.
func TrustCloudflare() []string {
	return []string{
		"173.245.48.0/20",
		"103.21.244.0/22",
		"103.22.200.0/22",
		"103.31.4.0/22",
		"141.101.64.0/18",
		"108.162.192.0/18",
		"190.93.240.0/20",
		"188.114.96.0/20",
		"197.234.240.0/22",
		"198.41.128.0/17",
		"162.158.0.0/15",
		"104.16.0.0/13",
		"104.24.0.0/14",
		"172.64.0.0/13",
		"131.0.72.0/22",
	}
}

// TrustPrivateNetworks returns standard RFC 1918 private IPv4 CIDR ranges.
func TrustPrivateNetworks() []string {
	return []string{
		"10.0.0.0/8",
		"172.16.0.0/12",
		"192.168.0.0/16",
		"127.0.0.0/8",
	}
}
