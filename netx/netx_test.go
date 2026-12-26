package netx_test

import (
	"net/http"
	"testing"

	"github.com/amarnathdbg101-coder/gox/netx"
)

func TestGetRealIP(t *testing.T) {
	req, _ := http.NewRequest(http.MethodGet, "http://localhost", nil)
	req.RemoteAddr = "127.0.0.1:8080"
	req.Header.Set("CF-Connecting-IP", "203.0.113.195")

	ip := netx.GetRealIP(req)
	if ip != "203.0.113.195" {
		t.Fatalf("expected CF-Connecting-IP '203.0.113.195', got '%s'", ip)
	}

	req.Header.Del("CF-Connecting-IP")
	req.Header.Set("X-Real-IP", "198.51.100.42")
	ip = netx.GetRealIP(req)
	if ip != "198.51.100.42" {
		t.Fatalf("expected X-Real-IP '198.51.100.42', got '%s'", ip)
	}
}

func TestInCIDRAndPrivate(t *testing.T) {
	if !netx.InCIDR("192.168.1.45", "192.168.1.0/24") {
		t.Fatalf("expected 192.168.1.45 to be in 192.168.1.0/24")
	}

	if netx.InCIDR("10.0.0.1", "192.168.1.0/24") {
		t.Fatalf("did not expect 10.0.0.1 to be in 192.168.1.0/24")
	}

	if !netx.IsPrivateIP("127.0.0.1") {
		t.Fatalf("expected 127.0.0.1 to be private IP")
	}

	if netx.IsPrivateIP("8.8.8.8") {
		t.Fatalf("did not expect 8.8.8.8 to be private IP")
	}
}
