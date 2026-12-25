package httpx

import (
	"bytes"
	"context"
	"errors"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

func TestClientRetriesAndGetJSON(t *testing.T) {
	type user struct {
		ID   int    `json:"id"`
		Name string `json:"name"`
	}

	var attempts atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		n := attempts.Add(1)
		if r.Method == http.MethodGet && n < 3 {
			w.WriteHeader(http.StatusServiceUnavailable)
			return
		}
		WriteJSON(w, http.StatusOK, user{ID: 1, Name: "Aman"})
	}))
	defer srv.Close()

	client := NewClient(WithTimeout(2*time.Second), WithRetries(3))
	client.retryWait = 5 * time.Millisecond // Fast test retries

	got, err := GetJSON[user](context.Background(), client, srv.URL)
	if err != nil {
		t.Fatalf("GetJSON failed: %v", err)
	}
	if got.ID != 1 || got.Name != "Aman" || attempts.Load() != 3 {
		t.Fatalf("unexpected result: got=%+v attempts=%d", got, attempts.Load())
	}

	// POST must NOT retry automatically (non-idempotent)
	var postAttempts atomic.Int32
	postSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		postAttempts.Add(1)
		w.WriteHeader(http.StatusServiceUnavailable)
	}))
	defer postSrv.Close()

	_, err = PostJSON[user, user](context.Background(), client, postSrv.URL, user{ID: 2})
	if err == nil || postAttempts.Load() != 1 {
		t.Fatalf("expected POST not to retry, attempts=%d err=%v", postAttempts.Load(), err)
	}
}

func TestClientMaxBodyBytes(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`{"msg":"` + strings.Repeat("a", 500) + `"}`))
	}))
	defer srv.Close()

	client := NewClient(WithMaxBodyBytes(64))
	_, err := GetJSON[map[string]string](context.Background(), client, srv.URL)
	if err == nil {
		t.Fatal("expected error when response exceeds maxBodyBytes")
	}
}

func TestDecodeJSONSecurity(t *testing.T) {
	type payload struct {
		Name string `json:"name"`
	}

	// 1. Valid JSON
	req := httptest.NewRequest(http.MethodPost, "/", strings.NewReader(`{"name":"go"}`))
	rec := httptest.NewRecorder()
	got, err := DecodeJSON[payload](rec, req, 1024)
	if err != nil || got.Name != "go" {
		t.Fatalf("valid DecodeJSON failed: %+v err=%v", got, err)
	}

	// 2. Unknown field rejected
	reqUnknown := httptest.NewRequest(http.MethodPost, "/", strings.NewReader(`{"name":"go","extra":1}`))
	if _, err := DecodeJSON[payload](httptest.NewRecorder(), reqUnknown, 1024); err == nil {
		t.Fatal("expected unknown field to be rejected")
	}

	// 3. Body size limit enforced
	reqBig := httptest.NewRequest(http.MethodPost, "/", strings.NewReader(`{"name":"`+strings.Repeat("x", 200)+`"}`))
	if _, err := DecodeJSON[payload](httptest.NewRecorder(), reqBig, 32); err == nil {
		t.Fatal("expected oversized body to fail")
	}
}

func TestBindJSONAndGetIntoPostInto(t *testing.T) {
	type item struct {
		Name string `json:"name"`
	}

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := BindJSON[item](r, 1024)
		WriteJSON(w, http.StatusOK, item{Name: "echo: " + body.Name})
	}))
	defer srv.Close()

	var out item
	err := PostInto(srv.URL, item{Name: "gox"}, &out)
	if err != nil || out.Name != "echo: gox" {
		t.Fatalf("PostInto failed: out=%+v err=%v", out, err)
	}
}

func TestHTTPErrorAndRestHelpers(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.Method {
		case http.MethodPut:
			WriteJSON(w, http.StatusOK, map[string]string{"status": "updated"})
		case http.MethodPatch:
			WriteJSON(w, http.StatusOK, map[string]string{"status": "patched"})
		case http.MethodDelete:
			WriteJSON(w, http.StatusNoContent, nil)
		case http.MethodGet:
			WriteError(w, http.StatusNotFound, "user not found")
		}
	}))
	defer srv.Close()

	c := NewClient()

	// 1. PutJSON
	resPut, err := PutJSON[map[string]string, map[string]string](context.Background(), c, srv.URL, map[string]string{"a": "b"})
	if err != nil || resPut["status"] != "updated" {
		t.Fatalf("PutJSON failed: %+v err=%v", resPut, err)
	}

	// 2. PatchJSON
	resPatch, err := PatchJSON[map[string]string, map[string]string](context.Background(), c, srv.URL, map[string]string{"a": "b"})
	if err != nil || resPatch["status"] != "patched" {
		t.Fatalf("PatchJSON failed: %+v err=%v", resPatch, err)
	}

	// 3. DeleteJSON
	_, err = DeleteJSON[map[string]string](context.Background(), c, srv.URL)
	if err != nil {
		t.Fatalf("DeleteJSON failed: %v", err)
	}

	// 4. HTTPError status inspection via errors.As
	_, err = GetJSON[map[string]string](context.Background(), c, srv.URL)
	var httpErr *HTTPError
	if !errors.As(err, &httpErr) || httpErr.StatusCode != http.StatusNotFound || !strings.Contains(httpErr.Message, "user not found") {
		t.Fatalf("expected HTTPError with 404 status, got err=%v", err)
	}
}

func TestSecurityHeadersMiddleware(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /test", func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	})

	h := Chain(mux, SecurityHeaders())
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/test", nil))

	if rec.Header().Get("X-Content-Type-Options") != "nosniff" || rec.Header().Get("X-Frame-Options") != "DENY" {
		t.Fatalf("SecurityHeaders missing or invalid: %+v", rec.Header())
	}
}

func TestMiddlewaresRecoverRequestIDLogger(t *testing.T) {
	var logBuf bytes.Buffer
	logger := slog.New(slog.NewJSONHandler(&logBuf, nil))

	mux := http.NewServeMux()
	mux.HandleFunc("GET /ok", func(w http.ResponseWriter, r *http.Request) {
		id := GetRequestID(r.Context())
		if id == "" {
			t.Error("expected RequestID in context")
		}
		WriteJSON(w, http.StatusCreated, map[string]string{"id": id})
	})
	mux.HandleFunc("GET /panic", func(w http.ResponseWriter, r *http.Request) {
		panic("unexpected crash")
	})

	h := Chain(mux, RequestID(), Logger(logger), Recover(logger))

	// Normal request
	recOK := httptest.NewRecorder()
	h.ServeHTTP(recOK, httptest.NewRequest(http.MethodGet, "/ok", nil))
	if recOK.Code != http.StatusCreated || recOK.Header().Get("X-Request-ID") == "" {
		t.Fatalf("unexpected /ok response: code=%d header=%q", recOK.Code, recOK.Header().Get("X-Request-ID"))
	}
	if !strings.Contains(logBuf.String(), `"status":201`) {
		t.Errorf("expected structured slog with status 201, got: %s", logBuf.String())
	}

	// Panic request -> must return 500 JSON without crashing
	recPanic := httptest.NewRecorder()
	h.ServeHTTP(recPanic, httptest.NewRequest(http.MethodGet, "/panic", nil))
	if recPanic.Code != http.StatusInternalServerError || !strings.Contains(recPanic.Body.String(), "internal server error") {
		t.Fatalf("expected 500 JSON on panic, got code=%d body=%s", recPanic.Code, recPanic.Body.String())
	}
}

func TestNewServerHardenedDefaultsAndGracefulShutdown(t *testing.T) {
	srv := NewServer("127.0.0.1:0", http.NewServeMux())
	if srv.ReadHeaderTimeout == 0 || srv.ReadTimeout == 0 || srv.WriteTimeout == 0 || srv.IdleTimeout == 0 {
		t.Fatal("expected all Slowloris/server timeouts to be configured by default")
	}

	ctx, cancel := context.WithCancel(context.Background())
	go func() {
		time.Sleep(30 * time.Millisecond)
		cancel()
	}()

	if err := ListenAndServeGraceful(ctx, srv, time.Second); err != nil {
		t.Fatalf("ListenAndServeGraceful failed: %v", err)
	}
}

func BenchmarkDecodeJSON(b *testing.B) {
	type item struct {
		ID   int    `json:"id"`
		Name string `json:"name"`
	}
	raw := []byte(`{"id":42,"name":"fast"}`)
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		req := httptest.NewRequest(http.MethodPost, "/", bytes.NewReader(raw))
		rec := httptest.NewRecorder()
		if _, err := DecodeJSON[item](rec, req, 1024); err != nil {
			b.Fatal(err)
		}
	}
}

func TestAuditRequestIDAndRetryAfter(t *testing.T) {
	// Unsafe X-Request-ID (space/control char) must be replaced, not echoed
	req := httptest.NewRequest(http.MethodGet, "/", nil)
	req.Header.Set("X-Request-ID", "bad id\r\ninjected")
	rec := httptest.NewRecorder()

	var captured string
	h := RequestID()(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		captured = GetRequestID(r.Context())
	}))
	h.ServeHTTP(rec, req)
	if captured == "" || strings.ContainsAny(captured, " \r\n") {
		t.Fatalf("expected sanitized request ID, got %q", captured)
	}

// Retry-After cap & HTTP-date parsing
	if d := parseRetryAfter("999999"); d != 60*time.Second {
		t.Errorf("expected Retry-After capped at 60s, got %v", d)
	}
	future := time.Now().Add(3 * time.Second).UTC().Format(http.TimeFormat)
	if d := parseRetryAfter(future); d <= 0 || d > 4*time.Second {
		t.Errorf("expected HTTP-date Retry-After ~3s, got %v", d)
	}

	// DoJSON with custom Authorization header + 204 No Content WriteJSON
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer tok" {
			WriteError(w, http.StatusUnauthorized, "missing auth")
			return
		}
		WriteJSON(w, http.StatusOK, map[string]bool{"ok": true})
	}))
	defer srv.Close()

	authReq, _ := http.NewRequestWithContext(context.Background(), http.MethodGet, srv.URL, nil)
	authReq.Header.Set("Authorization", "Bearer tok")
	res, err := DoJSON[map[string]bool](NewClient(), authReq)
	if err != nil || !res["ok"] {
		t.Fatalf("DoJSON with custom header failed: %+v err=%v", res, err)
	}

	noContentRec := httptest.NewRecorder()
	WriteJSON(noContentRec, http.StatusNoContent, map[string]string{"ignored": "yes"})
	if noContentRec.Body.Len() != 0 {
		t.Errorf("expected empty body on 204 No Content, got %q", noContentRec.Body.String())
	}

	// WithNetwork("tcp4") smoke check against local IPv4 test server
	c4 := NewClient(WithNetwork("tcp4"))
	res4, err := GetJSON[map[string]bool](context.Background(), c4, srv.URL)
	if err == nil && res4["ok"] {
		t.Log("unexpected 200")
	} else if !strings.Contains(err.Error(), "401") {
		t.Fatalf("expected IPv4 connection to reach server and get 401, got %v", err)
	}
}
