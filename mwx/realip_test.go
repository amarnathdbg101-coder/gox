package mwx

import (
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestRealIPWalksForwardedChainFromNearestProxy(t *testing.T) {
	var gotIP string
	handler := RealIP(WithTrustedProxies("10.0.0.0/8"))(http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) {
		gotIP = GetRealIP(r.Context())
	}))
	request := httptest.NewRequest(http.MethodGet, "/", nil)
	request.RemoteAddr = "10.0.0.2:1234"
	request.Header.Set("X-Forwarded-For", "203.0.113.99, 198.51.100.7, 10.0.0.1")

	handler.ServeHTTP(httptest.NewRecorder(), request)

	if gotIP != "198.51.100.7" {
		t.Fatalf("real IP = %q, want nearest untrusted hop 198.51.100.7", gotIP)
	}
}

func TestRealIPIgnoresMalformedForwardedChain(t *testing.T) {
	var gotIP string
	handler := RealIP(WithTrustedProxies("10.0.0.0/8"))(http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) {
		gotIP = GetRealIP(r.Context())
	}))
	request := httptest.NewRequest(http.MethodGet, "/", nil)
	request.RemoteAddr = "10.0.0.2:1234"
	request.Header.Set("X-Forwarded-For", "198.51.100.7, invalid")

	handler.ServeHTTP(httptest.NewRecorder(), request)

	if gotIP != "10.0.0.2" {
		t.Fatalf("malformed chain real IP = %q, want trusted remote 10.0.0.2", gotIP)
	}
}

func TestRealIPUnmapsIPv4MappedTrustedProxy(t *testing.T) {
	var gotIP string
	handler := RealIP(WithTrustedProxies("10.0.0.0/8"))(http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) {
		gotIP = GetRealIP(r.Context())
	}))
	request := httptest.NewRequest(http.MethodGet, "/", nil)
	request.RemoteAddr = "[::ffff:10.0.0.2]:1234"
	request.Header.Set("X-Forwarded-For", "198.51.100.7")

	handler.ServeHTTP(httptest.NewRecorder(), request)

	if gotIP != "198.51.100.7" {
		t.Fatalf("real IP = %q, want 198.51.100.7", gotIP)
	}
}
