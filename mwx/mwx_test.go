package mwx

import (
	"bytes"
	"compress/gzip"
	"context"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"
)

func TestChainConditionalAndHeartbeat(t *testing.T) {
	called := 0
	counterMW := func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			called++
			next.ServeHTTP(w, r)
		})
	}

	h := Chain(
		http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			_, _ = w.Write([]byte("hello"))
		}),
		Heartbeat("/health"),
		Conditional(func(r *http.Request) bool { return r.URL.Path != "/skip" }, counterMW),
	)

	// Heartbeat bypasses downstream
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/health", nil))
	if rec.Code != 200 || rec.Body.String() != "ok" || called != 0 {
		t.Fatalf("heartbeat failed: code=%d body=%q called=%d", rec.Code, rec.Body.String(), called)
	}

	// Conditional skips /skip
	h.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest(http.MethodGet, "/skip", nil))
	if called != 0 {
		t.Fatalf("expected /skip not to trigger counterMW")
	}

	// Normal route triggers counterMW
	h.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest(http.MethodGet, "/api", nil))
	if called != 1 {
		t.Fatalf("expected /api to trigger counterMW once, got %d", called)
	}
}

func TestNoCacheStripSlashesAndSetHeader(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /users", func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	})

	h := Chain(
		mux,
		NoCache(),
		StripSlashes(),
		SetHeader("X-Custom-App", "StudySilo"),
	)

	rec := httptest.NewRecorder()
	// Call with trailing slash: /users/
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/users/", nil))

	if rec.Code != http.StatusOK {
		t.Fatalf("expected /users/ to be stripped to /users and succeed, got status %d", rec.Code)
	}
	if rec.Header().Get("Cache-Control") != "no-cache, no-store, must-revalidate" {
		t.Errorf("NoCache header missing: %s", rec.Header().Get("Cache-Control"))
	}
	if rec.Header().Get("X-Custom-App") != "StudySilo" {
		t.Errorf("SetHeader value missing: %s", rec.Header().Get("X-Custom-App"))
	}
}

func TestObservabilityRecoverRequestIDLogger(t *testing.T) {
	var logBuf bytes.Buffer
	logger := slog.New(slog.NewJSONHandler(&logBuf, nil))

	h := Chain(
		http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.URL.Path == "/panic" {
				panic("boom")
			}
			w.WriteHeader(http.StatusCreated)
			_, _ = w.Write([]byte("created"))
		}),
		Recover(WithRecoverLogger(logger), WithStackTrace(false)),
		RequestID(),
		Logger(WithLogger(logger), WithSkipPaths("/silent")),
	)

	// Unsafe incoming X-Request-ID is sanitized/replaced
	req := httptest.NewRequest(http.MethodGet, "/ok", nil)
	req.Header.Set("X-Request-ID", "bad\nid")
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != 201 || strings.Contains(rec.Header().Get("X-Request-ID"), "\n") {
		t.Fatalf("unexpected response/request-id: code=%d id=%q", rec.Code, rec.Header().Get("X-Request-ID"))
	}

	// Panic returns 500 JSON
	recPanic := httptest.NewRecorder()
	h.ServeHTTP(recPanic, httptest.NewRequest(http.MethodGet, "/panic", nil))
	if recPanic.Code != 500 || !strings.Contains(recPanic.Body.String(), "internal server error") {
		t.Fatalf("panic recovery failed: code=%d body=%s", recPanic.Code, recPanic.Body.String())
	}

	// Skip path does not log
	before := logBuf.Len()
	h.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest(http.MethodGet, "/silent", nil))
	if logBuf.Len() != before {
		t.Errorf("expected /silent not to log")
	}
}

func TestRealIPSpoofingProtection(t *testing.T) {
	var gotIP string
	h := RealIP(WithTrustedProxies("10.0.0.0/8"))(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotIP = GetRealIP(r.Context())
	}))

	// 1. Untrusted RemoteAddr -> ignore spoofed X-Forwarded-For!
	reqUntrusted := httptest.NewRequest(http.MethodGet, "/", nil)
	reqUntrusted.RemoteAddr = "203.0.113.5:1234"
	reqUntrusted.Header.Set("X-Forwarded-For", "1.2.3.4")
	h.ServeHTTP(httptest.NewRecorder(), reqUntrusted)
	if gotIP != "203.0.113.5" {
		t.Fatalf("untrusted proxy spoofed IP! got %q", gotIP)
	}

	// 2. Trusted Proxy -> extract real client IP
	reqTrusted := httptest.NewRequest(http.MethodGet, "/", nil)
	reqTrusted.RemoteAddr = "10.0.1.5:1234"
	reqTrusted.Header.Set("X-Forwarded-For", "198.51.100.7, 10.0.1.5")
	h.ServeHTTP(httptest.NewRecorder(), reqTrusted)
	if gotIP != "198.51.100.7" {
		t.Fatalf("expected trusted proxy IP 198.51.100.7, got %q", gotIP)
	}
}

func TestCORSAndSecurityHeaders(t *testing.T) {
	// Wildcard + Credentials must panic at setup
	func() {
		defer func() {
			if recover() == nil {
				t.Fatal("expected CORS wildcard + credentials to panic")
			}
		}()
		_ = CORS(WithAllowedOrigins("*"), WithAllowCredentials())
	}()

	h := Chain(
		http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			_, _ = w.Write([]byte("ok"))
		}),
		SecurityHeaders(WithCSP("default-src 'self'"), WithHSTS("max-age=31536000")),
		CORS(WithAllowedOrigins("https://app.example.com"), WithAllowCredentials()),
	)

	// Preflight OPTIONS
	req := httptest.NewRequest(http.MethodOptions, "/api", nil)
	req.Header.Set("Origin", "https://app.example.com")
	req.Header.Set("X-Forwarded-Proto", "https")
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)

	if rec.Code != http.StatusNoContent {
		t.Fatalf("expected 204 on preflight, got %d", rec.Code)
	}
	if rec.Header().Get("Access-Control-Allow-Origin") != "https://app.example.com" ||
		rec.Header().Get("X-Content-Type-Options") != "nosniff" ||
		rec.Header().Get("Strict-Transport-Security") == "" {
		t.Fatalf("missing expected CORS/Security headers: %+v", rec.Header())
	}
}

func TestRateLimitConcurrency(t *testing.T) {
	h := RateLimit(WithRate(1, 3))(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	}))

	var wg sync.WaitGroup
	var okCount, limitedCount int
	var mu sync.Mutex

	for i := 0; i < 6; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			req := httptest.NewRequest(http.MethodGet, "/", nil)
			req.RemoteAddr = "192.0.2.1:5000"
			rec := httptest.NewRecorder()
			h.ServeHTTP(rec, req)
			mu.Lock()
			if rec.Code == 200 {
				okCount++
			} else if rec.Code == 429 {
				limitedCount++
			}
			mu.Unlock()
		}()
	}
	wg.Wait()

	if okCount != 3 || limitedCount != 3 {
		t.Fatalf("expected 3 allowed & 3 limited, got ok=%d limited=%d", okCount, limitedCount)
	}
}

func TestCompressAndAuthAndResilience(t *testing.T) {
	type userCtxKey struct{}

	// 1. Gzip Compress
	compHandler := Compress()(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/204" {
			w.WriteHeader(http.StatusNoContent)
			return
		}
		_, _ = w.Write([]byte(strings.Repeat("hello world ", 20)))
	}))

	req := httptest.NewRequest(http.MethodGet, "/data", nil)
	req.Header.Set("Accept-Encoding", "gzip")
	rec := httptest.NewRecorder()
	compHandler.ServeHTTP(rec, req)

	if rec.Header().Get("Content-Encoding") != "gzip" {
		t.Fatalf("expected gzip Content-Encoding")
	}
	gr, err := gzip.NewReader(rec.Body)
	if err != nil {
		t.Fatalf("gzip.NewReader failed: %v", err)
	}
	unpacked, _ := io.ReadAll(gr)
	_ = gr.Close()
	if !strings.HasPrefix(string(unpacked), "hello world") {
		t.Fatalf("unexpected unpacked gzip body: %q", string(unpacked))
	}

	// 204 must NOT be gzipped
	req204 := httptest.NewRequest(http.MethodGet, "/204", nil)
	req204.Header.Set("Accept-Encoding", "gzip")
	rec204 := httptest.NewRecorder()
	compHandler.ServeHTTP(rec204, req204)
	if rec204.Body.Len() != 0 || rec204.Header().Get("Content-Encoding") != "" {
		t.Fatalf("204 should not have gzip body/encoding")
	}

	// 2. BearerAuth + Timeout + MaxBodyBytes
	protected := Chain(
		http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if _, ok := r.Context().Deadline(); !ok {
				t.Error("expected Timeout deadline on context")
			}
			_, err := io.ReadAll(r.Body)
			if err == nil {
				t.Error("expected MaxBodyBytes error on oversized body")
			}
			w.WriteHeader(http.StatusOK)
		}),
		BearerAuth(func(ctx context.Context, token string) (context.Context, error) {
			if token != "valid-tok" {
				return nil, errors.New("bad token")
			}
			return context.WithValue(ctx, userCtxKey{}, "u1"), nil
		}),
		Timeout(2*time.Second),
		MaxBodyBytes(10),
	)

	// Missing token -> 401
	recUnauth := httptest.NewRecorder()
	protected.ServeHTTP(recUnauth, httptest.NewRequest(http.MethodPost, "/", nil))
	if recUnauth.Code != 401 {
		t.Fatalf("expected 401, got %d", recUnauth.Code)
	}

	// Valid token + oversized body
	reqAuth := httptest.NewRequest(http.MethodPost, "/", strings.NewReader("0123456789abcdef"))
	reqAuth.Header.Set("Authorization", "Bearer valid-tok")
	protected.ServeHTTP(httptest.NewRecorder(), reqAuth)
}

func BenchmarkMiddlewareStack(b *testing.B) {
	h := Chain(
		http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.WriteHeader(http.StatusOK)
		}),
		Recover(),
		RequestID(),
		RealIP(),
		SecurityHeaders(),
		CORS(),
	)

	req := httptest.NewRequest(http.MethodGet, "/bench", nil)
	req.RemoteAddr = "127.0.0.1:8080"
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
	}
}

func BenchmarkRateLimitParallel(b *testing.B) {
	h := RateLimit(WithRate(1_000_000, 1_000_000))(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	}))
	ips := []string{"10.0.0.1:1", "10.0.0.2:1", "10.0.0.3:1", "10.0.0.4:1", "10.0.0.5:1", "10.0.0.6:1"}

	b.ReportAllocs()
	b.RunParallel(func(pb *testing.PB) {
		i := 0
		for pb.Next() {
			req := httptest.NewRequest(http.MethodGet, "/", nil)
			req.RemoteAddr = ips[i%len(ips)]
			i++
			h.ServeHTTP(httptest.NewRecorder(), req)
		}
	})
}

func TestAuditMwxEdgeCases(t *testing.T) {
	// 1. HEAD request must skip gzip Content-Encoding
	comp := Compress()(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	}))
	headReq := httptest.NewRequest(http.MethodHead, "/", nil)
	headReq.Header.Set("Accept-Encoding", "gzip")
	headRec := httptest.NewRecorder()
	comp.ServeHTTP(headRec, headReq)
	if headRec.Header().Get("Content-Encoding") != "" {
		t.Errorf("HEAD should not set Content-Encoding: gzip")
	}

	// 2. Case-insensitive CORS origin match
	corsH := CORS(WithAllowedOrigins("https://App.Example.com"))(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	}))
	corsReq := httptest.NewRequest(http.MethodGet, "/", nil)
	corsReq.Header.Set("Origin", "https://app.example.com")
	corsRec := httptest.NewRecorder()
	corsH.ServeHTTP(corsRec, corsReq)
	if corsRec.Header().Get("Access-Control-Allow-Origin") != "https://app.example.com" {
		t.Errorf("expected case-insensitive CORS match, got %q", corsRec.Header().Get("Access-Control-Allow-Origin"))
	}

	// 3. Case-insensitive "bearer " scheme
	authH := BearerAuth(func(ctx context.Context, tok string) (context.Context, error) {
		if tok != "abc" {
			return nil, errors.New("bad")
		}
		return ctx, nil
	})(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	}))
	authReq := httptest.NewRequest(http.MethodGet, "/", nil)
	authReq.Header.Set("Authorization", "bearer abc")
	authRec := httptest.NewRecorder()
	authH.ServeHTTP(authRec, authReq)
	if authRec.Code != http.StatusOK {
		t.Errorf("expected lowercase 'bearer' scheme to succeed, got %d", authRec.Code)
	}
}
