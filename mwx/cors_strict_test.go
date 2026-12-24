package mwx

import (
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestCORSStrictPreflightValidatesRequestedMethodAndHeaders(t *testing.T) {
	handler := CORS(
		WithAllowedOrigins("https://app.example"),
		WithAllowedMethods(http.MethodGet, http.MethodPost),
		WithAllowedHeaders("Content-Type", "X-Request-ID"),
		WithStrictPreflight(true),
	)(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusOK)
	}))

	tests := []struct {
		name       string
		method     string
		headers    string
		wantStatus int
	}{
		{name: "allowed request", method: http.MethodPost, headers: "content-type, X-Request-ID", wantStatus: http.StatusNoContent},
		{name: "disallowed method", method: http.MethodDelete, headers: "Content-Type", wantStatus: http.StatusForbidden},
		{name: "case-sensitive method", method: "post", headers: "Content-Type", wantStatus: http.StatusForbidden},
		{name: "missing method", headers: "Content-Type", wantStatus: http.StatusForbidden},
		{name: "disallowed header", method: http.MethodPost, headers: "X-Unknown", wantStatus: http.StatusForbidden},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			request := httptest.NewRequest(http.MethodOptions, "/", nil)
			request.Header.Set("Origin", "https://app.example")
			request.Header.Set("Access-Control-Request-Method", tt.method)
			request.Header.Set("Access-Control-Request-Headers", tt.headers)
			response := httptest.NewRecorder()

			handler.ServeHTTP(response, request)

			if response.Code != tt.wantStatus {
				t.Fatalf("status = %d, want %d", response.Code, tt.wantStatus)
			}
		})
	}
}

func TestCORSStrictPreflightIsOptIn(t *testing.T) {
	handler := CORS(
		WithAllowedOrigins("https://app.example"),
		WithAllowedMethods(http.MethodGet),
	)(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusOK)
	}))
	request := httptest.NewRequest(http.MethodOptions, "/", nil)
	request.Header.Set("Origin", "https://app.example")
	request.Header.Set("Access-Control-Request-Method", http.MethodDelete)
	response := httptest.NewRecorder()

	handler.ServeHTTP(response, request)

	if response.Code != http.StatusNoContent {
		t.Fatalf("default preflight status = %d, want %d", response.Code, http.StatusNoContent)
	}
}
