# `netx` — Spoof-Proof Real IP Extractor & CIDR Subnet Matcher

A zero-dependency network security and IP utilities library for Go featuring **spoof-proof client IP extraction**, **zero-alloc CIDR subnet matching**, and **private network guards** (`github.com/amarnathdbg101-coder/gox/netx`).

---

## 🚀 Complete Feature & Method Reference

### 1. Spoof-Proof Real Client IP Extraction (`GetRealIP`)
```go
// Extracts real client IP behind Nginx, Cloudflare, Traefik, or AWS ALB without header spoofing
clientIP := netx.GetRealIP(r, netx.TrustCloudflare()...)
```

### 2. Zero-Alloc CIDR Subnet Matcher (`InCIDR`)
```go
// Checks if IP belongs to any given CIDR range in O(1) space using net/netip
isInternal := netx.InCIDR("192.168.1.45", "192.168.1.0/24", "10.0.0.0/8") // true
```

### 3. Private Network & Loopback Guard (`IsPrivateIP`)
```go
// Checks if IP is loopback, RFC 1918 private, link-local, or multicast
if netx.IsPrivateIP(ip) {
	// Reject public access / prevent SSRF
}
```

---

## 📋 API Function & Option Cheat Sheet

| Function / Method | Description |
| :--- | :--- |
| `netx.GetRealIP(r, trustedProxies...)` | Extracts real client IP checking Cloudflare, X-Real-IP, XFF, and RemoteAddr |
| `netx.InCIDR(ip, cidrRanges...)` | Reports whether IP belongs to any given CIDR subnet range |
| `netx.IsPrivateIP(ip)` | Reports whether IP is loopback, RFC 1918 private, link-local, or multicast |
| `netx.TrustCloudflare()` | Returns IPv4 CIDR ranges for Cloudflare reverse proxies |
| `netx.TrustPrivateNetworks()` | Returns standard RFC 1918 private network CIDR ranges |
